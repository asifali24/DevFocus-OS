package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"devfocus-os/internal/state"
)

func TestControlAPISecurityHardening(t *testing.T) {
	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatalf("state.Open: %v", err)
	}
	if err := store.SetInitialPassword("audit-pass-2026"); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}
	srv := New(store, "127.0.0.1:8787", "127.0.0.1:8788")

	// 1. DNS Rebinding defense: reject unknown Host header
	req := httptest.NewRequest(http.MethodGet, "http://evil.rebind.test:8788/api/status", nil)
	req.Host = "evil.rebind.test:8788"
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for DNS rebinding Host, got %d", rr.Code)
	}

	// 2. Wildcard localhost port Origin defense: reject untrusted http://localhost:3000
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8788/api/status", nil)
	req.Host = "127.0.0.1:8788"
	req.Header.Set("Origin", "http://localhost:3000")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted localhost:3000 origin, got %d", rr.Code)
	}

	// 3. CSRF defense: POST without X-DevFocus-Client: 1 rejected on /api/free/start & /api/commitment-lock
	for _, ep := range []string{"/api/free/start", "/api/commitment-lock"} {
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788"+ep, bytes.NewReader([]byte(`{}`)))
		req.Host = "127.0.0.1:8788"
		rr = httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for POST %s missing X-DevFocus-Client, got %d", ep, rr.Code)
		}
	}

	// 4. Cross-site Sec-Fetch-Site rejected even with header
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/free/start", nil)
	req.Host = "127.0.0.1:8788"
	req.Header.Set(ClientHeader, "1")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: cross-site, got %d", rr.Code)
	}

	// 5. Valid authorized POST succeeds
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/free/start", nil)
	req.Host = "127.0.0.1:8788"
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for authorized POST /api/free/start, got %d: %s", rr.Code, rr.Body.String())
	}

	// 6. POST /api/heartbeat with multi-screen tabId works cleanly
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/heartbeat",
		bytes.NewReader([]byte(`{"tabId":"screen-2","active":true,"nonDev":true}`)))
	req.Host = "127.0.0.1:8788"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"activeNonDevTabs":1`) {
		t.Fatalf("expected 200 with activeNonDevTabs=1 for POST /api/heartbeat, got %d: %s", rr.Code, rr.Body.String())
	}

	// 7. POST /api/commitment-lock activates 30-day lock and blocks subsequent /api/unlock even with valid password!
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/commitment-lock",
		bytes.NewReader([]byte(`{"password":"audit-pass-2026","days":30}`)))
	req.Host = "127.0.0.1:8788"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"commitmentLocked":true`) {
		t.Fatalf("expected 200 with commitmentLocked=true, got %d: %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/unlock",
		bytes.NewReader([]byte(`{"password":"audit-pass-2026","minutes":30,"startNow":true}`)))
	req.Host = "127.0.0.1:8788"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code == http.StatusOK {
		t.Fatalf("SECURITY FAILURE: /api/unlock succeeded while Commitment Lock is active! body=%s", rr.Body.String())
	}

	// 8. Dashboard security headers & ZERO adult/porn keywords exposed in Dashboard HTML, /api/status, or /api/rules!
	forbiddenLeakTerms := []string{"porn", "pornhub", "xvideos", "xnxx", "xhamster", "nsfw", "onlyfans", "chaturbate"}
	for _, path := range []string{"/", "/api/status", "/api/rules"} {
		req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8788"+path, nil)
		req.Host = "127.0.0.1:8788"
		rr = httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", path, rr.Code)
		}
		lowerBody := strings.ToLower(rr.Body.String())
		for _, term := range forbiddenLeakTerms {
			if strings.Contains(lowerBody, term) {
				t.Fatalf("REQUIREMENT VIOLATION: %s leaked hidden internal term %q!", path, term)
			}
		}
		if path == "/" {
			if rr.Header().Get("X-Frame-Options") != "DENY" ||
				rr.Header().Get("X-Content-Type-Options") != "nosniff" ||
				rr.Header().Get("Content-Security-Policy") == "" {
				t.Fatalf("missing security headers on dashboard: %+v", rr.Header())
			}
		}
	}

	// 9. /proxy.pac routes YouTube + blocked social/OTT sites to proxy and returns DIRECT for general traffic
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8788/proxy.pac", nil)
	req.Host = "127.0.0.1:8788"
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for /proxy.pac, got %d", rr.Code)
	}
	pac := rr.Body.String()
	if !strings.Contains(pac, `"instagram.com"`) || !strings.Contains(pac, `"netflix.com"`) || !strings.Contains(pac, `return "DIRECT";`) {
		t.Fatalf("unexpected /proxy.pac content:\n%s", pac)
	}
}
