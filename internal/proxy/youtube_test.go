package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"devfocus-os/internal/state"
)

func TestIsYouTubeHost(t *testing.T) {
	yes := []string{"youtube.com:443", "www.youtube.com:443", "m.youtube.com:443", "music.youtube.com:443", "youtu.be:443"}
	for _, h := range yes {
		if !IsYouTubeHost(h) {
			t.Errorf("expected %s to be YouTube host", h)
		}
	}
	no := []string{"google.com:443", "github.com:443", "mail.google.com:443", "chase.com:443", "notyoutube.com:443", "i.ytimg.com:443"}
	for _, h := range no {
		if IsYouTubeHost(h) {
			t.Errorf("expected %s NOT to be intercepted", h)
		}
	}
}

func TestNativeFeedPassthroughPaths(t *testing.T) {
	// Home, Search, and Sidebar APIs MUST pass through untouched so YouTube works 100% natively!
	for _, p := range []string{"/youtubei/v1/browse", "/youtubei/v1/search", "/youtubei/v1/next"} {
		if shouldInspectYouTubePath(p) {
			t.Errorf("expected %s to pass through natively without inspection", p)
		}
	}
	// Player API and HTML pages MUST be inspected for playback blocking + pill injection.
	for _, p := range []string{"/youtubei/v1/player", "/watch", "/", "/results"} {
		if !shouldInspectYouTubePath(p) {
			t.Errorf("expected %s to be inspected", p)
		}
	}
}

func TestFilterPlayerAPIResponse(t *testing.T) {
	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatalf("state.Open: %v", err)
	}

	nonDevPayload := `{
		"videoDetails": {"videoId": "abc123", "title": "24 Hours Eating Only Fast Food Challenge!", "author": "FoodVlog"},
		"playabilityStatus": {"status": "OK"},
		"streamingData": {"formats": [{"url": "https://example.com/video.mp4"}]},
		"adPlacements": [{"adPlacementRenderer": {}}]
	}`

	out, mod := FilterPlayerAPIResponse([]byte(nonDevPayload), store)
	if !mod {
		t.Fatal("expected non-dev player response to be modified")
	}
	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal filtered: %v", err)
	}
	if _, hasStream := parsed["streamingData"]; hasStream {
		t.Fatal("expected streamingData to be stripped for non-dev video")
	}
	if _, hasAds := parsed["adPlacements"]; hasAds {
		t.Fatal("expected adPlacements to be stripped")
	}
	ps := parsed["playabilityStatus"].(map[string]any)
	if ps["status"] != "UNPLAYABLE" {
		t.Fatalf("expected UNPLAYABLE status, got %v", ps["status"])
	}
	if _, hasErrScreen := ps["errorScreen"]; !hasErrScreen {
		t.Fatal("expected playerErrorMessageRenderer errorScreen in UNPLAYABLE response")
	}

	// Dev video keeps streamingData while still stripping ads!
	devPayload := `{
		"videoDetails": {"videoId": "xyz789", "title": "Java 21 Virtual Threads Deep Dive", "author": "DevTalks"},
		"playabilityStatus": {"status": "OK"},
		"streamingData": {"formats": [{"url": "https://example.com/dev.mp4"}]},
		"adPlacements": [{"adPlacementRenderer": {}}]
	}`
	outDev, _ := FilterPlayerAPIResponse([]byte(devPayload), store)
	var parsedDev map[string]any
	_ = json.Unmarshal(outDev, &parsedDev)
	if _, hasStream := parsedDev["streamingData"]; !hasStream {
		t.Fatal("expected streamingData preserved for Java dev video")
	}
	if _, hasAds := parsedDev["adPlacements"]; hasAds {
		t.Fatal("expected ads stripped even on dev video")
	}
}

func TestExtractInitialPlayerAndInjectNonce(t *testing.T) {
	sampleHTML := `<!doctype html><html><head><script nonce="abcXYZ123">var ytInitialPlayerResponse = {"videoDetails":{"videoId":"v1","title":"Funny Prank Compilation","author":"PrankTV"}};</script></head><body></body></html>`

	info, ok := ExtractInitialPlayerVideoInfo([]byte(sampleHTML))
	if !ok {
		t.Fatal("expected ExtractInitialPlayerVideoInfo to succeed")
	}
	if info.Title != "Funny Prank Compilation" || info.Channel != "PrankTV" {
		t.Fatalf("unexpected info: %+v", info)
	}

	store, _ := state.Open(t.TempDir())
	injected := string(InjectIntoHTML([]byte(sampleHTML), "", store.Status()))
	if !strings.Contains(injected, `<script id="dfos-script" nonce="abcXYZ123">`) {
		t.Fatal("expected injected script to carry YouTube CSP nonce")
	}
	if !strings.Contains(injected, `"builtinTopics"`) {
		t.Fatal("expected synchronously embedded builtinTopics bootstrap payload")
	}
}

func TestProxyRejectsNonYouTubeAndSSRFTargets(t *testing.T) {
	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatalf("state.Open: %v", err)
	}
	srv := New(store, nil, nil)

	// Reject arbitrary CONNECT hosts and non-443 ports (prevents SSRF / open proxy abuse)
	for _, host := range []string{"example.com:443", "127.0.0.1:8788", "169.254.169.254:80", "www.youtube.com:8080"} {
		req := httptest.NewRequest(http.MethodConnect, "http://"+host, nil)
		req.Host = host
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for CONNECT %s, got %d", host, rr.Code)
		}
	}

	// Reject non-YouTube plain HTTP proxy requests
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8788/api/status", nil)
	req.Host = "127.0.0.1:8788"
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for plain HTTP SSRF to 127.0.0.1:8788, got %d", rr.Code)
	}

	// Blocked Social Media, OTT, Distractions, and hidden Adult hosts return crisp 403 without leaking category names
	for _, host := range []string{"instagram.com:443", "www.netflix.com:443", "cricbuzz.com:443", "pornhub.com:443", "www.xvideos.com:80"} {
		req := httptest.NewRequest(http.MethodConnect, "http://"+host, nil)
		req.Host = host
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden || !strings.Contains(rr.Body.String(), "blocked by DevFocus OS") {
			t.Fatalf("expected 403 'blocked by DevFocus OS' for %s, got %d: %q", host, rr.Code, rr.Body.String())
		}
		if strings.Contains(strings.ToLower(rr.Body.String()), "porn") || strings.Contains(strings.ToLower(rr.Body.String()), "adult") {
			t.Fatalf("response for %s leaked internal category term: %q", host, rr.Body.String())
		}
	}
}
