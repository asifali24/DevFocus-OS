package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"devfocus-os/internal/blocker"
	"devfocus-os/internal/cert"
	"devfocus-os/internal/matcher"
	"devfocus-os/internal/state"
)

// Server is a local HTTP/HTTPS forward proxy that passes all non-YouTube traffic
// transparently via TCP tunneling, while intercepting only YouTube hosts to enforce DevFocus OS.
type Server struct {
	store          *state.Store
	ca             *cert.CA
	controlHandler http.Handler
	transport      *http.Transport
}

// New creates a new YouTube-scoped MITM proxy Server.
func New(store *state.Store, ca *cert.CA, controlHandler http.Handler) *Server {
	return &Server{
		store:          store,
		ca:             ca,
		controlHandler: controlHandler,
		transport: &http.Transport{
			Proxy: nil, // Never loop back into the system proxy!
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			ExpectContinueTimeout: 1 * time.Second,
			DisableCompression:    true, // We explicitly manage gzip on intercepted responses
		},
	}
}

// ServeHTTP handles both CONNECT tunnels and plain HTTP proxy requests.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		s.handleConnect(w, r)
		return
	}
	s.handlePlainHTTP(w, r)
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	target := r.Host
	if !strings.Contains(target, ":") {
		target += ":443"
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		http.Error(w, "forbidden: invalid host", http.StatusForbidden)
		return
	}
	// Block Social Media, OTT, Distractions, custom domains, and built-in restricted domains immediately (zero MITM, zero upstream dial!)
	if blocked, _ := blocker.IsBlockedHost(host, s.store.Config().Sites); blocked {
		http.Error(w, "blocked by DevFocus OS", http.StatusForbidden)
		return
	}
	if port != "443" || !IsYouTubeHost(host) {
		// Strict YouTube-only proxy: reject non-YouTube hosts & non-443 ports to prevent SSRF / open proxy abuse.
		// Non-YouTube traffic goes DIRECT via /proxy.pac and never touches this port.
		http.Error(w, "forbidden: DevFocus OS proxy only permits YouTube HTTPS (port 443)", http.StatusForbidden)
		return
	}

	s.mitmYouTube(w, net.JoinHostPort(strings.ToLower(host), "443"))
}

// mitmYouTube terminates TLS locally ONLY for YouTube domains, then serves proxied HTTP/1.1 over it.
func (s *Server) mitmYouTube(w http.ResponseWriter, target string) {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		host = target
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	rawConn, bufRW, err := hj.Hijack()
	if err != nil {
		return
	}

	if _, err := rawConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		_ = rawConn.Close()
		return
	}

	clientConn := &bufferedConn{Conn: rawConn, r: bufRW.Reader}

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := strings.ToLower(strings.TrimSpace(hello.ServerName))
			if name == "" {
				name = host
			}
			if !IsYouTubeHost(name) {
				return nil, fmt.Errorf("rejected non-YouTube SNI: %q", name)
			}
			return s.ca.GetCertificate(name)
		},
	}

	tlsConn := tls.Server(clientConn, tlsCfg)
	if err := tlsConn.Handshake(); err != nil {
		_ = tlsConn.Close()
		return
	}

	ln := newOneShotListener(tlsConn)
	mitmSrv := &http.Server{
		Handler: http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
			reqHost := strings.ToLower(strings.TrimSpace(req.Host))
			if reqHost == "" {
				reqHost = host
			}
			// Prevent Host header spoofing inside a YouTube CONNECT tunnel
			if !IsYouTubeHost(reqHost) {
				http.Error(rw, "forbidden: mismatched non-YouTube Host header", http.StatusForbidden)
				return
			}
			req.URL.Scheme = "https"
			req.URL.Host = reqHost
			s.handleYouTubeRequest(rw, req)
		}),
		ReadHeaderTimeout: 15 * time.Second,
	}

	err = mitmSrv.Serve(ln)
	if err != nil && !errors.Is(err, errListenerClosed) && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("mitm serve (%s): %v", host, err)
	}
}

func (s *Server) handlePlainHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Scheme == "" {
		r.URL.Scheme = "http"
	}
	if r.URL.Host == "" {
		r.URL.Host = r.Host
	}

	if blocked, _ := blocker.IsBlockedHost(r.URL.Host, s.store.Config().Sites); blocked {
		http.Error(w, "blocked by DevFocus OS", http.StatusForbidden)
		return
	}
	if !IsYouTubeHost(r.URL.Host) {
		http.Error(w, "forbidden: DevFocus OS proxy only permits YouTube hosts", http.StatusForbidden)
		return
	}
	s.handleYouTubeRequest(w, r)
}

func (s *Server) handleYouTubeRequest(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// 1. Same-origin virtual Control API & Dashboard mounted inside youtube.com
	if strings.HasPrefix(path, "/__devfocus_api__/") || strings.HasPrefix(path, "/__devfocus__") {
		if s.controlHandler != nil {
			s.controlHandler.ServeHTTP(w, r)
			return
		}
	}

	// Record user activity on YouTube so Free Mode does not auto-pause while watching
	s.store.TouchActivity()

	filteringActive := s.store.IsFilteringActive()
	cfg := s.store.Config()

	// 1b. Neutralize YouTube's Service Worker (sw.js) so Chrome NEVER serves stale cached HTML bypassing DevFocus
	if path == "/sw.js" || strings.HasPrefix(path, "/sw.js?") {
		swBody := []byte("self.addEventListener('install',function(){self.skipWaiting();});self.addEventListener('activate',function(e){e.waitUntil(self.registration.unregister());});")
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(swBody)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(swBody)
		return
	}

	// 1c. Block YouTube-only ad endpoints (mirrors youtube-dev-focus declarativeNetRequest rules)
	if cfg.Filter.BlockAds && isYouTubeAdPath(path) {
		s.store.RecordAdsBlocked(1)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// 2. Hard-block YouTube Shorts routes & Shorts API when HideShorts is enabled
	if filteringActive && cfg.Filter.HideShorts {
		if strings.HasPrefix(path, "/shorts/") || path == "/shorts" {
			snap := s.store.Status()
			s.store.RecordVideoDecision("YouTube Shorts ("+path+")", "YouTube Shorts", matcher.Decision{
				Allow:  false,
				Reason: "shorts_hidden",
			}, state.ModeDevFocus)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(buildBlockedPageHTML("YouTube Shorts Blocked", "YouTube Shorts", "shorts_hidden", snap)))
			return
		}
		if strings.HasPrefix(path, "/youtubei/v1/reel/reel_item_watch") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"playabilityStatus":{"status":"UNPLAYABLE","reason":"YouTube Shorts blocked by DevFocus OS"}}`))
			return
		}
	}

	// 3. Forward request upstream to real YouTube
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	stripHopHeaders(outReq.Header)

	shouldInspect := shouldInspectYouTubePath(path)
	if shouldInspect {
		// Ask YouTube for gzip or identity so we can decode cleanly without brotli/zstd deps
		outReq.Header.Set("Accept-Encoding", "gzip")
	}

	resp, err := s.transport.RoundTrip(outReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("YouTube upstream error: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if !shouldInspect {
		copyHeaders(w.Header(), resp.Header)
		w.Header().Del("Alt-Svc")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isHTML := strings.Contains(ct, "text/html")
	isPlayerAPI := strings.HasPrefix(path, "/youtubei/v1/player") && strings.Contains(ct, "application/json")

	if !isHTML && !isPlayerAPI {
		copyHeaders(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	bodyBytes, err := readMaybeGzip(resp)
	if err != nil {
		http.Error(w, "failed reading upstream response", http.StatusBadGateway)
		return
	}

	// 4. Handle `/youtubei/v1/player` JSON (blocks non-dev playback on SPA clicks + strips player ads)
	if isPlayerAPI {
		filtered, _ := FilterPlayerAPIResponse(bodyBytes, s.store)
		writeModifiedResponse(w, resp, filtered)
		return
	}

	// 5. Handle `/watch` direct HTML loads: hard-block non-dev video in DevFocus Mode,
	// or track server-side non-dev playback hold in Free Mode.
	if isHTML && path == "/watch" {
		if info, ok := ExtractInitialPlayerVideoInfo(bodyBytes); ok {
			dec := s.store.Matcher().Evaluate(info)
			if filteringActive {
				s.store.RecordVideoDecision(info.Title, info.Channel, dec, state.ModeDevFocus)
				if !dec.Allow {
					snap := s.store.Status()
					blockedHTML := []byte(buildBlockedPageHTML(info.Title, info.Channel, dec.Reason, snap))
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.Header().Set("Cache-Control", "no-store")
					w.Header().Set("X-Frame-Options", "DENY")
					w.Header().Set("X-Content-Type-Options", "nosniff")
					w.Header().Set("Content-Length", strconv.Itoa(len(blockedHTML)))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(blockedHTML)
					return
				}
			} else {
				if dec.Allow {
					s.store.ClearServerNonDevPlayback()
				} else {
					s.store.TouchServerNonDevPlayback()
				}
			}
		}
	}

	// 6. Inject exact youtube-dev-focus DOM filter + ad blocker + floating OS pill (synchronously bootstrapped)
	injected := InjectIntoHTML(bodyBytes, resp.Header.Get("Content-Security-Policy"), s.store.Status())
	writeModifiedResponse(w, resp, injected)
}

func isYouTubeAdPath(path string) bool {
	return strings.HasPrefix(path, "/pagead/") ||
		strings.HasPrefix(path, "/api/stats/ads") ||
		strings.HasPrefix(path, "/ptracking") ||
		strings.HasPrefix(path, "/get_midroll_info")
}

func shouldInspectYouTubePath(path string) bool {
	// Only inspect video playback API (/youtubei/v1/player) and HTML pages.
	// All feed APIs (/youtubei/v1/browse, /search, /next) pass through 100% untouched at full native speed!
	if strings.HasPrefix(path, "/youtubei/v1/player") {
		return true
	}
	for _, prefix := range []string{"/s/", "/yts/", "/generate_204", "/api/stats", "/ptracking", "/pcs/", "/pagead/", "/youtubei/"} {
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}
	return true
}

func readMaybeGzip(resp *http.Response) ([]byte, error) {
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	}
	return io.ReadAll(io.LimitReader(reader, 25<<20)) // 25MB safety cap
}

func writeModifiedResponse(w http.ResponseWriter, orig *http.Response, body []byte) {
	copyHeaders(w.Header(), orig.Header)
	w.Header().Del("Alt-Svc")
	w.Header().Del("Content-Encoding")
	w.Header().Del("Transfer-Encoding")
	w.Header().Del("ETag")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.WriteHeader(orig.StatusCode)
	_, _ = w.Write(body)
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		if isHopHeader(k) {
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func stripHopHeaders(h http.Header) {
	for _, k := range []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		h.Del(k)
	}
}

func isHopHeader(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	default:
		return false
	}
}

// bufferedConn ensures bytes already buffered by http.Server's bufio.Reader are read first.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) {
	if b.r.Buffered() > 0 {
		return b.r.Read(p)
	}
	return b.Conn.Read(p)
}

var errListenerClosed = errors.New("one-shot listener closed")

// oneShotListener feeds a single hijacked TLS connection into http.Server.
type oneShotListener struct {
	ch   chan net.Conn
	addr net.Addr
	once sync.Once
}

func newOneShotListener(c net.Conn) *oneShotListener {
	ch := make(chan net.Conn, 1)
	ch <- c
	return &oneShotListener{ch: ch, addr: c.LocalAddr()}
}

func (l *oneShotListener) Accept() (net.Conn, error) {
	c, ok := <-l.ch
	if !ok {
		return nil, errListenerClosed
	}
	// Close channel right after delivering the one connection so http.Server exits once this conn finishes
	l.Close()
	return c, nil
}

func (l *oneShotListener) Close() error {
	l.once.Do(func() { close(l.ch) })
	return nil
}

func (l *oneShotListener) Addr() net.Addr {
	return l.addr
}

// ensure bytes package usage stays clean
var _ = bytes.NewReader
