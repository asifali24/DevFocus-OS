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
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>DevFocus OS — Control Dashboard</title>
<style>
  :root {
    --bg: #020617; --card: #0f172a; --card2: #1e293b; --border: rgba(148,163,184,0.2);
    --text: #f8fafc; --muted: #94a3b8; --accent: #38bdf8; --green: #22c55e; --amber: #f59e0b; --red: #ef4444;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0; background: var(--bg); color: var(--text);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    line-height: 1.5;
  }
  .wrap { max-width: 980px; margin: 0 auto; padding: 28px 20px 60px; }
  header { display: flex; justify-content: space-between; align-items: center; gap: 16px; flex-wrap: wrap; margin-bottom: 24px; }
  .title { font-size: 24px; font-weight: 800; letter-spacing: -0.02em; }
  .sub { font-size: 13px; color: var(--muted); }
  .pill {
    display: inline-flex; align-items: center; gap: 8px; padding: 8px 14px;
    border-radius: 999px; font-size: 13px; font-weight: 700;
    background: rgba(34,197,94,0.14); color: #4ade80; border: 1px solid rgba(34,197,94,0.35);
  }
  .pill.free { background: rgba(245,158,11,0.14); color: #fbbf24; border-color: rgba(245,158,11,0.4); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 16px; margin-bottom: 20px; }
  .card {
    background: var(--card); border: 1px solid var(--border); border-radius: 16px; padding: 20px;
  }
  .card h2 { margin: 0 0 12px; font-size: 16px; font-weight: 700; }
  .big-timer { font-size: 38px; font-weight: 800; font-variant-numeric: tabular-nums; margin: 8px 0 4px; }
  .bar-bg { height: 10px; background: var(--card2); border-radius: 999px; overflow: hidden; margin: 12px 0; }
  .bar-fill { height: 100%; background: linear-gradient(90deg, #38bdf8, #22c55e); transition: width 0.3s; }
  .bar-fill.low { background: linear-gradient(90deg, #f59e0b, #ef4444); }
  .stats-row { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; margin-top: 12px; }
  .stat { background: var(--card2); border-radius: 12px; padding: 12px; text-align: center; }
  .stat .v { font-size: 20px; font-weight: 800; color: var(--accent); }
  .stat .k { font-size: 11px; color: var(--muted); }
  .btn {
    padding: 10px 16px; border-radius: 10px; border: 1px solid var(--border);
    background: var(--card2); color: var(--text); font-size: 13px; font-weight: 600; cursor: pointer;
  }
  .btn:hover { border-color: var(--accent); }
  .btn.primary { background: #0284c7; border-color: #38bdf8; }
  .btn.amber { background: #b45309; border-color: #f59e0b; }
  .btn.green { background: #15803d; border-color: #22c55e; }
  .btn:disabled { opacity: 0.45; cursor: not-allowed; }
  input, select, textarea {
    width: 100%; padding: 9px 12px; border-radius: 10px; border: 1px solid var(--border);
    background: var(--card2); color: var(--text); font-size: 13px; margin-bottom: 10px;
  }
  label { display: block; font-size: 12px; color: var(--muted); margin-bottom: 4px; }
  .msg { font-size: 13px; min-height: 20px; margin-top: 6px; }
  .msg.ok { color: #4ade80; }
  .msg.err { color: #f87171; }
  .topics-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 8px; margin: 10px 0 16px; }
  .topic-item {
    display: flex; align-items: center; gap: 8px; padding: 8px 10px; border-radius: 10px;
    background: var(--card2); border: 1px solid var(--border); font-size: 12px; cursor: pointer;
  }
  .topic-item input { width: auto; margin: 0; }
  .toggles { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 14px; }
  .toggles label { display: inline-flex; align-items: center; gap: 6px; color: var(--text); font-size: 13px; cursor: pointer; }
  .toggles input { width: auto; margin: 0; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid var(--border); }
  th { color: var(--muted); font-weight: 600; }
  .tag { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 700; }
  .tag.allow { background: rgba(34,197,94,0.15); color: #4ade80; }
  .tag.block { background: rgba(239,68,68,0.15); color: #f87171; }
  .row-2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <div class="title">DevFocus OS</div>
      <div class="sub">System-Wide YouTube Focus Proxy · All Browsers &amp; Incognito Protected</div>
    </div>
    <div id="mode-pill" class="pill">● DevFocus Active</div>
  </header>

  <div id="setup-card" class="card" style="display:none;margin-bottom:20px;border-color:rgba(245,158,11,0.65);background:rgba(120,53,15,0.22);">
    <h2>🔐 First-Run Setup: Create Your Master Password</h2>
    <div class="sub" style="margin-bottom:12px;">Set your Master Password now (minimum 8 characters). Required to unlock extra non-dev time beyond 2h/day, change rules, or uninstall DevFocus OS.</div>
    <div class="row-2">
      <div><label>Master Password</label><input id="setup-p1" type="password" placeholder="Create password (min 8 chars)" /></div>
      <div><label>Confirm Master Password</label><input id="setup-p2" type="password" placeholder="Confirm password" /></div>
    </div>
    <button id="setup-btn" class="btn primary">Lock With Master Password</button>
    <div id="setup-msg" class="msg"></div>
  </div>

  <div class="grid">
    <div class="card">
      <h2>Interval &amp; Daily Non-Dev Allowance</h2>
      <div id="timer-val" class="big-timer">--:--:--</div>
      <div id="timer-sub" class="sub">Loading...</div>
      <div id="interval-sub" class="sub" style="color:#38bdf8;margin-top:4px;font-weight:600;"></div>
      <div id="cooldown-banner" style="display:none;margin-top:10px;padding:10px 12px;border-radius:10px;background:rgba(239,68,68,0.14);border:1px solid rgba(248,113,113,0.4);color:#fca5a5;font-size:12px;font-weight:600;"></div>
      <div class="bar-bg"><div id="budget-bar" class="bar-fill" style="width:100%"></div></div>
      <div style="display:flex;gap:10px;flex-wrap:wrap;margin-top:14px;">
        <button id="toggle-free-btn" class="btn amber">Start Free Mode Interval</button>
        <a href="https://www.youtube.com" target="_blank" class="btn" style="text-decoration:none;">Open YouTube</a>
      </div>
      <div id="free-msg" class="msg"></div>
    </div>

    <div class="card">
      <h2>Unlock Extra Time (Master Password)</h2>
      <div id="unlock-locked-banner" style="display:none;padding:12px;border-radius:12px;background:rgba(239,68,68,0.14);border:1px solid rgba(248,113,113,0.45);color:#fca5a5;font-size:13px;margin-bottom:12px;"></div>
      <div id="unlock-form">
        <div class="sub" style="margin-bottom:12px;">Once your daily allowance is exhausted, only your Master Password can grant extra time (disabled during Commitment Lock).</div>
        <label>Master Password</label>
        <input id="unlock-pwd" type="password" placeholder="Enter Master Password" />
        <label>Extra Time to Grant Today</label>
        <select id="unlock-mins">
          <option value="15">+15 minutes</option>
          <option value="30" selected>+30 minutes</option>
          <option value="60">+60 minutes</option>
          <option value="120">+120 minutes</option>
        </select>
        <button id="unlock-btn" class="btn primary" style="width:100%;">Unlock &amp; Start Free Mode</button>
        <div id="unlock-msg" class="msg"></div>
      </div>
    </div>
  </div>

  <div class="card" style="margin-bottom:20px;border-color:rgba(245,158,11,0.45);">
    <h2>🔒 Dynamic Commitment Lock (Default 30 Days)</h2>
    <div id="commit-status" class="sub" style="margin-bottom:12px;">When enabled, you CANNOT reset timers, unlock extra time, relax topic/site rules, or uninstall DevFocus OS until the lock expires — even with your Master Password.</div>
    <div class="row-2">
      <div>
        <label>Lock Duration (days, 1–365)</label>
        <input id="commit-days" type="number" min="1" max="365" value="30" />
      </div>
      <div>
        <label>Master Password</label>
        <input id="commit-pwd" type="password" placeholder="Enter Master Password to lock" />
      </div>
    </div>
    <label style="display:flex;align-items:center;gap:8px;color:var(--text);font-size:12px;margin:4px 0 12px;cursor:pointer;">
      <input id="commit-confirm" type="checkbox" style="width:auto;margin:0;" />
      I understand this lock CANNOT be removed or shortened early, even with my Master Password.
    </label>
    <button id="commit-btn" class="btn amber">Activate Commitment Lock</button>
    <div id="commit-msg" class="msg"></div>
  </div>

  <div class="card" style="margin-bottom:20px;">
    <h2>Today's Protection Summary</h2>
    <div class="stats-row">
      <div class="stat"><div id="stat-blocked" class="v">0</div><div class="k">Non-Dev Videos Blocked</div></div>
      <div class="stat"><div id="stat-allowed" class="v">0</div><div class="k">Dev Videos Allowed</div></div>
      <div class="stat"><div id="stat-ads" class="v">0</div><div class="k">YouTube Ads Stripped</div></div>
    </div>
  </div>

  <div class="card" style="margin-bottom:20px;">
    <h2>Topic Packs, Intervals &amp; Blocked Websites (Master Password Required to Save)</h2>
    <div class="row-2">
      <div>
        <label>Daily Non-Dev Allowance (minutes, default 120)</label>
        <input id="cfg-limit" type="number" min="0" max="720" value="120" />
      </div>
      <div>
        <label>Max Minutes Per Single Interval (default 30)</label>
        <input id="cfg-interval" type="number" min="5" max="240" value="30" />
      </div>
    </div>
    <div class="row-2">
      <div>
        <label>Minimum Cooldown Gap Between Intervals (minutes, default 240 = 4h)</label>
        <input id="cfg-cooldown" type="number" min="15" max="1440" value="240" />
      </div>
      <div>
        <label>Auto-Pause Free Mode After Idle (minutes)</label>
        <input id="cfg-idle" type="number" min="1" max="120" value="5" />
      </div>
    </div>

    <div class="toggles">
      <label><input id="t-shorts" type="checkbox" checked /> Block YouTube Shorts</label>
      <label><input id="t-endscreen" type="checkbox" checked /> Filter Endscreen</label>
      <label><input id="t-comments" type="checkbox" /> Hide Comments</label>
      <label><input id="t-ads" type="checkbox" checked /> Block YouTube Ads</label>
      <label><input id="t-noise" type="checkbox" checked /> Exclude Gaming/Noise Collisions</label>
      <label><input id="t-pill" type="checkbox" checked /> Show Floating Pill</label>
    </div>

    <label style="margin-top:8px;color:#38bdf8;font-weight:700;">OS-Level Website Blocker (Social Media, OTT &amp; Distractions)</label>
    <div class="toggles" style="margin-top:6px;">
      <label><input id="s-social" type="checkbox" checked /> Block Social Media (Instagram, X, Facebook, Reddit, TikTok...)</label>
      <label><input id="s-ott" type="checkbox" checked /> Block OTT &amp; Streaming (Netflix, Prime, Hotstar, JioCinema, Twitch...)</label>
      <label><input id="s-distract" type="checkbox" checked /> Block Distraction Sites (9GAG, Cricbuzz, Dream11, gaming portals...)</label>
    </div>
    <label>Additional Custom Blocked Domains (comma-separated, e.g. news.ycombinator.com, chess.com)</label>
    <input id="s-custom" type="text" placeholder="e.g. instagram.com, netflix.com, example.com" />

    <label>15 Built-in Programming &amp; CS Topic Packs</label>
    <div id="topics-grid" class="topics-grid"></div>

    <div class="row-2">
      <div>
        <label>Custom Topics (comma-separated — quick add below)</label>
        <input id="cfg-custom" type="text" placeholder="e.g. Kafka, Razorpay, gRPC, Solidity" />
        <div id="quick-topics" style="display:flex;flex-wrap:wrap;gap:6px;margin:-4px 0 12px;"></div>
      </div>
      <div>
        <label>Trusted Channels Whitelist (comma-separated — quick add below)</label>
        <input id="cfg-channels" type="text" placeholder="e.g. ByteByteGo, NeetCode, Telusko" />
        <div id="quick-channels" style="display:flex;flex-wrap:wrap;gap:6px;margin:-4px 0 12px;"></div>
      </div>
    </div>

    <label>Master Password (Required to Save Changes)</label>
    <div style="display:flex;gap:10px;flex-wrap:wrap;">
      <input id="cfg-pwd" type="password" placeholder="Enter Master Password to apply settings" style="flex:1;margin:0;" />
      <button id="save-cfg-btn" class="btn primary">Save Settings</button>
    </div>
    <div id="cfg-msg" class="msg"></div>
  </div>

  <div class="card" style="margin-bottom:20px;">
    <h2>Change Master Password</h2>
    <div class="row-2">
      <div>
        <label>Current Master Password</label>
        <input id="pw-cur" type="password" placeholder="Current password" />
      </div>
      <div>
        <label>New Master Password (min 8 chars)</label>
        <input id="pw-new" type="password" placeholder="New password" />
      </div>
    </div>
    <button id="pw-btn" class="btn">Update Password</button>
    <div id="pw-msg" class="msg"></div>
  </div>

  <div class="card">
    <h2>Recent YouTube Filtering Log</h2>
    <table>
      <thead><tr><th>Time</th><th>Status</th><th>Video / Title</th><th>Channel</th><th>Reason</th></tr></thead>
      <tbody id="log-body"><tr><td colspan="5" style="color:var(--muted);">No YouTube video checks yet today.</td></tr></tbody>
    </table>
  </div>
</div>

<script>
(function () {
  var API = '__API_PREFIX__';
  var builtinTopics = [];
  var currentStatus = null;
  var formPopulated = false;

  var QUICK_TOPICS = ['Kafka', 'Microservices', 'Redis', 'PostgreSQL', 'gRPC', 'Spring AI', 'Golang', 'GraphQL', 'WebRTC', 'LangChain'];
  var QUICK_CHANNELS = ['ByteByteGo', 'NeetCode', 'Fireship', 'Hussein Nasser', 'Telusko', 'take U forward', 'Java Brains', 'Amigoscode'];

  function renderQuickChips(containerId, inputId, items) {
    var box = document.getElementById(containerId);
    if (!box) return;
    box.textContent = '';
    items.forEach(function (label) {
      var chip = document.createElement('button');
      chip.type = 'button';
      chip.textContent = '+ ' + label;
      chip.style.cssText = 'padding:4px 9px;border-radius:999px;border:1px solid rgba(56,189,248,0.35);background:rgba(30,41,59,0.85);color:#cbd5e1;font-size:11px;cursor:pointer;';
      chip.addEventListener('click', function () {
        var inp = document.getElementById(inputId);
        var cur = inp.value.split(',').map(function (s) { return s.trim(); }).filter(Boolean);
        if (!cur.some(function (x) { return x.toLowerCase() === label.toLowerCase(); })) {
          cur.push(label);
          inp.value = cur.join(', ');
        }
      });
      box.appendChild(chip);
    });
  }
  renderQuickChips('quick-topics', 'cfg-custom', QUICK_TOPICS);
  renderQuickChips('quick-channels', 'cfg-channels', QUICK_CHANNELS);

  function fmtHMS(sec) {
    sec = Math.max(0, Math.floor(sec || 0));
    var h = Math.floor(sec / 3600);
    var m = Math.floor((sec % 3600) / 60);
    var s = sec % 60;
    return String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0') + ':' + String(s).padStart(2, '0');
  }

  function renderTopics(disabledList) {
    var grid = document.getElementById('topics-grid');
    grid.textContent = '';
    var disabled = {};
    (disabledList || []).forEach(function (id) { disabled[id] = true; });
    builtinTopics.forEach(function (t) {
      var lbl = document.createElement('label');
      lbl.className = 'topic-item';
      var cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.value = t.id;
      cb.checked = !disabled[t.id];
      var span = document.createElement('span');
      span.textContent = t.name;
      lbl.appendChild(cb);
      lbl.appendChild(span);
      grid.appendChild(lbl);
    });
  }

  function populateForm(s) {
    document.getElementById('cfg-limit').value = Math.round((s.dailyLimitSeconds || 7200) / 60);
    document.getElementById('cfg-interval').value = Math.round((s.intervalDurationSeconds || 1800) / 60);
    document.getElementById('cfg-cooldown').value = Math.round((s.cooldownGapSeconds || 14400) / 60);
    document.getElementById('cfg-idle').value = Math.round((s.autoPauseIdleSeconds || 300) / 60);
    var f = s.filter || {};
    document.getElementById('t-shorts').checked = Boolean(f.hideShorts);
    document.getElementById('t-endscreen').checked = Boolean(f.hideEndscreen);
    document.getElementById('t-comments').checked = Boolean(f.hideComments);
    document.getElementById('t-ads').checked = Boolean(f.blockAds);
    document.getElementById('t-noise').checked = Boolean(f.excludeGamingNoise);
    document.getElementById('t-pill').checked = Boolean(f.showStatusPill);
    document.getElementById('cfg-custom').value = (f.customTopics || []).filter(function (x) { return x.enabled; }).map(function (x) { return x.label; }).join(', ');
    document.getElementById('cfg-channels').value = (f.trustedChannels || []).filter(function (x) { return x.enabled; }).map(function (x) { return x.name; }).join(', ');
    var sites = s.sites || {};
    document.getElementById('s-social').checked = sites.blockSocialMedia !== false;
    document.getElementById('s-ott').checked = sites.blockOtt !== false;
    document.getElementById('s-distract').checked = sites.blockDistractions !== false;
    document.getElementById('s-custom').value = (sites.customBlockedDomains || []).join(', ');
    renderTopics(f.disabledBuiltinTopics || []);
    formPopulated = true;
  }

  function renderStatus(s) {
    currentStatus = s;
    document.getElementById('setup-card').style.display = s.passwordConfigured ? 'none' : 'block';
    var isFree = !s.filteringActive;
    var cd = s.cooldownRemainingSeconds || 0;
    var pill = document.getElementById('mode-pill');
    if (isFree) {
      pill.textContent = '● Free Mode Interval Active' + (s.activeNonDevTabs > 0 ? ' (' + s.activeNonDevTabs + ' screen' + (s.activeNonDevTabs > 1 ? 's' : '') + ' playing)' : '');
      pill.className = 'pill free';
    } else if (cd > 0) {
      pill.textContent = '● DevFocus Active · Cooldown ' + fmtHMS(cd);
      pill.className = 'pill';
    } else {
      pill.textContent = '● DevFocus Active (Strict)';
      pill.className = 'pill';
    }

    document.getElementById('timer-val').textContent = fmtHMS(s.remainingSeconds);
    var usedMin = Math.floor((s.usedSeconds || 0) / 60);
    var totalMin = Math.floor((s.totalBudgetSeconds || 7200) / 60);
    document.getElementById('timer-sub').textContent = 'Daily pool: used ' + usedMin + 'm of ' + totalMin + 'm (' + s.date + ')';

    var intMaxMin = Math.round((s.intervalDurationSeconds || 1800) / 60);
    var cdHours = ((s.cooldownGapSeconds || 14400) / 3600).toFixed(1).replace(/\.0$/, '');
    document.getElementById('interval-sub').textContent = 'Current interval left: ' + fmtHMS(s.intervalRemainingSeconds) + ' (max ' + intMaxMin + 'm / interval · ' + cdHours + 'h min gap)';

    var cdBanner = document.getElementById('cooldown-banner');
    if (cd > 0) {
      cdBanner.style.display = 'block';
      cdBanner.textContent = '⏳ Mandatory Cooldown Active — Next Free Mode interval unlocks in ' + fmtHMS(cd);
    } else {
      cdBanner.style.display = 'none';
    }

    var unlockBanner = document.getElementById('unlock-locked-banner');
    var unlockForm = document.getElementById('unlock-form');
    var commitStatus = document.getElementById('commit-status');
    var commitBtn = document.getElementById('commit-btn');
    if (s.commitmentLocked) {
      unlockBanner.style.display = 'block';
      unlockBanner.textContent = '🔒 Commitment Lock Active until ' + s.commitmentLockedUntil + '. Extra time unlocks, timer resets, rule relaxations, and uninstall are disabled even with your Master Password.';
      unlockForm.style.display = 'none';
      commitStatus.textContent = '🔒 ACTIVE until ' + s.commitmentLockedUntil + ' (' + Math.ceil((s.commitmentRemainingSeconds || 0) / 86400) + ' days remaining). You may only extend it further.';
      commitStatus.style.color = '#fbbf24';
      commitBtn.textContent = 'Extend Commitment Lock';
    } else {
      unlockBanner.style.display = 'none';
      unlockForm.style.display = 'block';
      commitStatus.textContent = 'Not locked. Activate to prevent timer resets, extra-time unlocks, rule weakening, and uninstall for N days (default 30) — even with your Master Password.';
      commitStatus.style.color = '';
      commitBtn.textContent = 'Activate Commitment Lock';
    }

    var pct = s.totalBudgetSeconds > 0 ? Math.max(0, Math.min(100, (s.remainingSeconds / s.totalBudgetSeconds) * 100)) : 0;
    var bar = document.getElementById('budget-bar');
    bar.style.width = pct + '%';
    bar.className = pct < 20 ? 'bar-fill low' : 'bar-fill';

    var btn = document.getElementById('toggle-free-btn');
    if (isFree) {
      btn.textContent = 'Stop Free Mode & Return to DevFocus';
      btn.className = 'btn green';
      btn.disabled = false;
    } else if (cd > 0) {
      btn.textContent = 'Cooldown Active (' + fmtHMS(cd) + ')';
      btn.className = 'btn';
      btn.disabled = true;
    } else if (s.remainingSeconds > 0) {
      btn.textContent = 'Start Free Mode Interval';
      btn.className = 'btn amber';
      btn.disabled = false;
    } else {
      btn.textContent = s.commitmentLocked ? 'Daily Limit Exhausted (Locked 🔒)' : 'Daily 2h Limit Exhausted (Use Password Unlock →)';
      btn.className = 'btn';
      btn.disabled = true;
    }

    document.getElementById('stat-blocked').textContent = s.videosBlockedToday || 0;
    document.getElementById('stat-allowed').textContent = s.videosAllowedToday || 0;
    document.getElementById('stat-ads').textContent = s.adsBlockedToday || 0;

    var tbody = document.getElementById('log-body');
    tbody.textContent = '';
    var list = s.recentActivity || [];
    if (!list.length) {
      var tr = document.createElement('tr');
      var td = document.createElement('td');
      td.colSpan = 5;
      td.style.color = 'var(--muted)';
      td.textContent = 'No YouTube video checks yet today.';
      tr.appendChild(td);
      tbody.appendChild(tr);
    } else {
      list.forEach(function (item) {
        var tr = document.createElement('tr');
        var tdTime = document.createElement('td'); tdTime.textContent = item.timestamp;
        var tdTag = document.createElement('td');
        var span = document.createElement('span');
        span.className = 'tag ' + (item.allow ? 'allow' : 'block');
        span.textContent = item.allow ? 'ALLOWED' : 'BLOCKED';
        tdTag.appendChild(span);
        var tdTitle = document.createElement('td'); tdTitle.textContent = item.title || '-';
        var tdCh = document.createElement('td'); tdCh.textContent = item.channel || '-';
        var tdR = document.createElement('td'); tdR.textContent = item.matchedBy ? (item.reason + ' (' + item.matchedBy + ')') : item.reason;
        tr.appendChild(tdTime); tr.appendChild(tdTag); tr.appendChild(tdTitle); tr.appendChild(tdCh); tr.appendChild(tdR);
        tbody.appendChild(tr);
      });
    }

    if (!formPopulated && builtinTopics.length) {
      populateForm(s);
    }
  }

  function refresh() {
    fetch(API + '/status').then(function (r) { return r.json(); }).then(renderStatus).catch(function () {});
  }

  fetch(API + '/rules').then(function (r) { return r.json(); }).then(function (d) {
    builtinTopics = d.builtinTopics || [];
    if (d.status) renderStatus(d.status);
  });
  setInterval(refresh, 2000);

  document.getElementById('toggle-free-btn').addEventListener('click', function () {
    var msg = document.getElementById('free-msg');
    msg.textContent = '';
    var ep = (currentStatus && !currentStatus.filteringActive) ? '/free/stop' : '/free/start';
    fetch(API + ep, { method: 'POST', headers: { 'X-DevFocus-Client': '1' } })
      .then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; return; }
        renderStatus(res.d);
      });
  });

  document.getElementById('unlock-btn').addEventListener('click', function () {
    var msg = document.getElementById('unlock-msg');
    msg.textContent = '';
    fetch(API + '/unlock', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({
        password: document.getElementById('unlock-pwd').value,
        minutes: Number(document.getElementById('unlock-mins').value),
        startNow: true
      })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Unlock failed'; return; }
        document.getElementById('unlock-pwd').value = '';
        msg.className = 'msg ok';
        msg.textContent = 'Unlocked! Extra time granted and Free Mode started.';
        renderStatus(res.d);
      });
  });

  document.getElementById('commit-btn').addEventListener('click', function () {
    var msg = document.getElementById('commit-msg');
    msg.textContent = '';
    if (!document.getElementById('commit-confirm').checked) {
      msg.className = 'msg err';
      msg.textContent = 'Please check the confirmation box first.';
      return;
    }
    var days = Number(document.getElementById('commit-days').value || 30);
    fetch(API + '/commitment-lock', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({
        password: document.getElementById('commit-pwd').value,
        days: days
      })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; return; }
        document.getElementById('commit-pwd').value = '';
        document.getElementById('commit-confirm').checked = false;
        msg.className = 'msg ok';
        msg.textContent = 'Commitment Lock activated until ' + res.d.commitmentLockedUntil + '!';
        renderStatus(res.d);
      });
  });

  document.getElementById('save-cfg-btn').addEventListener('click', function () {
    var msg = document.getElementById('cfg-msg');
    msg.textContent = '';
    var disabled = [];
    document.querySelectorAll('#topics-grid input[type="checkbox"]').forEach(function (cb) {
      if (!cb.checked) disabled.push(cb.value);
    });
    var customTopics = document.getElementById('cfg-custom').value.split(',').map(function (s) { return s.trim(); }).filter(Boolean).map(function (s) {
      return { id: s.toLowerCase(), label: s, enabled: true };
    });
    var trustedChannels = document.getElementById('cfg-channels').value.split(',').map(function (s) { return s.trim(); }).filter(Boolean).map(function (s) {
      return { id: s.toLowerCase(), name: s, enabled: true };
    });
    var customDomains = document.getElementById('s-custom').value.split(',').map(function (s) { return s.trim(); }).filter(Boolean);

    fetch(API + '/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({
        password: document.getElementById('cfg-pwd').value,
        dailyLimitMinutes: Number(document.getElementById('cfg-limit').value),
        intervalMinutes: Number(document.getElementById('cfg-interval').value),
        cooldownMinutes: Number(document.getElementById('cfg-cooldown').value),
        autoPauseMinutes: Number(document.getElementById('cfg-idle').value),
        filter: {
          disabledBuiltinTopics: disabled,
          customTopics: customTopics,
          trustedChannels: trustedChannels,
          hideShorts: document.getElementById('t-shorts').checked,
          hideEndscreen: document.getElementById('t-endscreen').checked,
          hideComments: document.getElementById('t-comments').checked,
          blockAds: document.getElementById('t-ads').checked,
          excludeGamingNoise: document.getElementById('t-noise').checked,
          showStatusPill: document.getElementById('t-pill').checked
        },
        sites: {
          blockSocialMedia: document.getElementById('s-social').checked,
          blockOtt: document.getElementById('s-ott').checked,
          blockDistractions: document.getElementById('s-distract').checked,
          customBlockedDomains: customDomains
        }
      })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Save failed'; return; }
        document.getElementById('cfg-pwd').value = '';
        msg.className = 'msg ok';
        msg.textContent = 'Settings & website blocks saved and applied live!';
        formPopulated = false;
        renderStatus(res.d);
      });
  });

  document.getElementById('setup-btn').addEventListener('click', function () {
    var msg = document.getElementById('setup-msg');
    msg.textContent = '';
    var p1 = document.getElementById('setup-p1').value;
    var p2 = document.getElementById('setup-p2').value;
    if (p1.length < 8) { msg.className = 'msg err'; msg.textContent = 'Password must be at least 8 characters.'; return; }
    if (p1 !== p2) { msg.className = 'msg err'; msg.textContent = 'Passwords do not match.'; return; }
    fetch(API + '/setup-password', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({ password: p1 })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; return; }
        document.getElementById('setup-p1').value = '';
        document.getElementById('setup-p2').value = '';
        renderStatus(res.d);
      });
  });

  document.getElementById('pw-btn').addEventListener('click', function () {
    var msg = document.getElementById('pw-msg');
    msg.textContent = '';
    fetch(API + '/password', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({
        currentPassword: document.getElementById('pw-cur').value,
        newPassword: document.getElementById('pw-new').value
      })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; return; }
        document.getElementById('pw-cur').value = '';
        document.getElementById('pw-new').value = '';
        msg.className = 'msg ok';
        msg.textContent = 'Master Password updated!';
      });
  });
})();
</script>
</body>
</html>
`
