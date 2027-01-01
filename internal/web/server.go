package web

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"devfocus-os/internal/blocker"
	"devfocus-os/internal/cert"
	"devfocus-os/internal/state"
	"devfocus-os/internal/topics"
)

const ClientHeader = "X-DevFocus-Client"

// Server exposes the DevFocus OS Control API and Web Dashboard on both
// http://127.0.0.1:8788 and https://www.youtube.com/__devfocus__/.
type Server struct {
	store         *state.Store
	proxyAddr     string
	controlAddr   string
	controlPort   string
	onConfigSaved func()
	mux           *http.ServeMux
}

// SetOnConfigSaved registers a callback invoked after config updates (e.g. to sync /etc/hosts).
func (s *Server) SetOnConfigSaved(fn func()) {
	s.onConfigSaved = fn
}

// New creates a new Control API & Dashboard HTTP handler.
func New(store *state.Store, proxyAddr, controlAddr string) *Server {
	if proxyAddr == "" {
		proxyAddr = store.Config().ProxyAddr
	}
	if proxyAddr == "" {
		proxyAddr = state.DefaultProxyAddr
	}
	if controlAddr == "" {
		controlAddr = store.Config().ControlAddr
	}
	if controlAddr == "" {
		controlAddr = state.DefaultControlAddr
	}
	_, port, err := net.SplitHostPort(controlAddr)
	if err != nil || port == "" {
		port = "8788"
	}
	s := &Server{
		store:       store,
		proxyAddr:   proxyAddr,
		controlAddr: controlAddr,
		controlPort: port,
		mux:         http.NewServeMux(),
	}

	// Dashboard UI & YouTube-only Proxy Auto-Config (PAC)
	s.mux.HandleFunc("/", s.handleDashboard)
	s.mux.HandleFunc("/proxy.pac", s.handleProxyPAC)
	s.mux.HandleFunc("/__devfocus__", s.handleDashboard)
	s.mux.HandleFunc("/__devfocus__/", s.handleDashboard)

	// API routes (both local control port and same-origin YouTube mount)
	for _, prefix := range []string{"/api", "/__devfocus_api__"} {
		s.mux.HandleFunc(prefix+"/status", s.handleStatus)
		s.mux.HandleFunc(prefix+"/heartbeat", s.handleHeartbeat)
		s.mux.HandleFunc(prefix+"/rules", s.handleRules)
		s.mux.HandleFunc(prefix+"/free/start", s.handleFreeStart)
		s.mux.HandleFunc(prefix+"/free/stop", s.handleFreeStop)
		s.mux.HandleFunc(prefix+"/unlock", s.handleUnlock)
		s.mux.HandleFunc(prefix+"/commitment-lock", s.handleCommitmentLock)
		s.mux.HandleFunc(prefix+"/config", s.handleConfig)
		s.mux.HandleFunc(prefix+"/password", s.handlePassword)
		s.mux.HandleFunc(prefix+"/setup-password", s.handleSetupPassword)
	}

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 1. Strict Host header validation (blocks DNS rebinding attacks against 127.0.0.1:8788)
	if !s.isAllowedHost(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden host"})
		return
	}
	// 2. Strict Origin validation (exact port only — no wildcard localhost ports!)
	if !s.isAllowedOrigin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden origin"})
		return
	}
	// 3. CSRF protection on all mutating POST requests
	if r.Method == http.MethodPost {
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-site request blocked"})
			return
		}
		if r.Header.Get(ClientHeader) != "1" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "missing required client header"})
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) isAllowedHost(r *http.Request) bool {
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if host == "" {
		return false
	}
	if strings.HasPrefix(r.URL.Path, "/__devfocus") {
		return cert.IsAllowedYouTubeHost(host)
	}
	return host == "127.0.0.1:"+s.controlPort ||
		host == "localhost:"+s.controlPort ||
		host == strings.ToLower(s.controlAddr)
}

func (s *Server) isAllowedOrigin(r *http.Request) bool {
	origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
	if origin == "" {
		return true
	}
	switch origin {
	case "http://127.0.0.1:" + s.controlPort,
		"http://localhost:" + s.controlPort,
		"https://www.youtube.com",
		"https://youtube.com",
		"https://m.youtube.com",
		"https://music.youtube.com":
		return true
	default:
		return false
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	// Pure read-only GET (no state mutation on GET!)
	writeJSON(w, http.StatusOK, s.store.Status())
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		TabID  string `json:"tabId"`
		Active bool   `json:"active"`
		NonDev bool   `json:"nonDev"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	snap := s.store.RecordTabHeartbeat(req.TabID, req.Active, req.NonDev)
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"builtinTopics": topics.BuiltinTopics,
		"noiseKeywords": topics.NoiseExclusionKeywords,
		"status":        s.store.Status(),
	})
}

func (s *Server) handleFreeStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	snap, err := s.store.StartFreeSession()
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleFreeStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	snap, err := s.store.StopFreeSession()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Password string `json:"password"`
		Minutes  int64  `json:"minutes"`
		StartNow bool   `json:"startNow"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	snap, err := s.store.UnlockExtraTime(req.Password, req.Minutes, req.StartNow)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleCommitmentLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Password string `json:"password"`
		Days     int64  `json:"days"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	if req.Days == 0 {
		req.Days = state.DefaultCommitmentLockDays
	}
	snap, err := s.store.ActivateCommitmentLock(req.Password, req.Days)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Password          string                     `json:"password"`
		DailyLimitMinutes int64                      `json:"dailyLimitMinutes"`
		IntervalMinutes   int64                      `json:"intervalMinutes"`
		CooldownMinutes   int64                      `json:"cooldownMinutes"`
		AutoPauseMinutes  int64                      `json:"autoPauseMinutes"`
		Filter            topics.FilterSettings      `json:"filter"`
		Sites             *blocker.SiteBlockSettings `json:"sites"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	snap, err := s.store.UpdateConfig(req.Password, state.ConfigUpdateParams{
		DailyLimitMinutes: req.DailyLimitMinutes,
		IntervalMinutes:   req.IntervalMinutes,
		CooldownMinutes:   req.CooldownMinutes,
		AutoPauseMinutes:  req.AutoPauseMinutes,
		Filter:            req.Filter,
		Sites:             req.Sites,
	})
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if s.onConfigSaved != nil {
		go s.onConfigSaved()
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	if err := s.store.ChangePassword(req.CurrentPassword, req.NewPassword); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetupPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}
	if err := s.store.SetInitialPassword(req.Password); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.store.Status())
}

func (s *Server) handleProxyPAC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	proxyAddr := s.proxyAddr
	if proxyAddr == "" {
		proxyAddr = state.DefaultProxyAddr
	}
	pac := blocker.BuildPACScript(proxyAddr, s.store.Config().Sites)
	w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(pac))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/__devfocus__" && r.URL.Path != "/__devfocus__/" {
		http.NotFound(w, r)
		return
	}
	apiPrefix := "/api"
	if strings.HasPrefix(r.URL.Path, "/__devfocus__") {
		apiPrefix = "/__devfocus_api__"
	}
	page := strings.ReplaceAll(dashboardHTML, "__API_PREFIX__", apiPrefix)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

