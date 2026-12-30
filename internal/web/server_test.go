package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"devfocus-os/internal/state"
)

func TestControlAPISecurityHardening(t *testing.T) {
	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatalf("state.Open: %v", err)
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

	// 3. CSRF defense: POST without X-DevFocus-Client: 1 rejected
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/free/start", nil)
	req.Host = "127.0.0.1:8788"
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for POST missing X-DevFocus-Client, got %d", rr.Code)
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

	// 5. Valid authorized POST succeeds + Dashboard returns strict security headers
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/free/start", nil)
	req.Host = "127.0.0.1:8788"
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for authorized POST /api/free/start, got %d: %s", rr.Code, rr.Body.String())
	}

	// 6. POST /api/heartbeat works cleanly
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8788/api/heartbeat", bytes.NewReader([]byte(`{"active":true,"nonDev":true}`)))
	req.Host = "127.0.0.1:8788"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ClientHeader, "1")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/heartbeat, got %d", rr.Code)
	}

	// 7. Dashboard security headers
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8788/", nil)
	req.Host = "127.0.0.1:8788"
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for dashboard, got %d", rr.Code)
	}
	if rr.Header().Get("X-Frame-Options") != "DENY" ||
		rr.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rr.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing security headers on dashboard: %+v", rr.Header())
	}
}
