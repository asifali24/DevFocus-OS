package web

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>DevFocus OS — Control Center</title>
<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'%3E%3Cdefs%3E%3ClinearGradient id='g' x1='0' y1='0' x2='1' y2='1'%3E%3Cstop offset='0' stop-color='%2338bdf8'/%3E%3Cstop offset='1' stop-color='%2322c55e'/%3E%3C/linearGradient%3E%3C/defs%3E%3Crect width='64' height='64' rx='15' fill='%230b1528'/%3E%3Cpath d='M32 10L51 17V34C51 44 42 51 32 55C22 51 13 44 13 34V17Z' fill='url(%23g)'/%3E%3Cpath d='M25 27L20 32L25 37M39 27L44 32L39 37M34 25L30 39' stroke='%23fff' stroke-width='3.2' stroke-linecap='round' stroke-linejoin='round' fill='none'/%3E%3C/svg%3E" />
<style>
  :root {
    --bg: #050914;
    --bg-grad: radial-gradient(circle at 18% -10%, rgba(56, 189, 248, 0.14), transparent 42%),
               radial-gradient(circle at 86% 0%, rgba(34, 197, 94, 0.10), transparent 38%),
               #050914;
    --card: rgba(15, 23, 42, 0.82);
    --card-solid: #0f172a;
    --surface: rgba(30, 41, 59, 0.72);
    --surface-hover: rgba(51, 65, 85, 0.72);
    --border: rgba(148, 163, 184, 0.16);
    --border-strong: rgba(148, 163, 184, 0.30);
    --text: #f8fafc;
    --muted: #94a3b8;
    --accent: #38bdf8;
    --accent-bg: rgba(56, 189, 248, 0.14);
    --green: #22c55e;
    --green-bg: rgba(34, 197, 94, 0.14);
    --amber: #f59e0b;
    --amber-bg: rgba(245, 158, 11, 0.14);
    --red: #f87171;
    --red-bg: rgba(239, 68, 68, 0.14);
    --radius: 18px;
  }
  * { box-sizing: border-box; }
  html, body { margin: 0; padding: 0; min-height: 100%; background: var(--bg-grad); color: var(--text); font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif; line-height: 1.5; -webkit-font-smoothing: antialiased; }
  .app { max-width: 1040px; margin: 0 auto; padding: 24px 20px 108px; }

  /* Top Header */
  .topbar { display: flex; justify-content: space-between; align-items: center; gap: 16px; flex-wrap: wrap; margin-bottom: 20px; }
  .brand { display: flex; align-items: center; gap: 12px; }
  .logo {
    width: 44px; height: 44px; border-radius: 12px; display: flex; align-items: center; justify-content: center;
    background: linear-gradient(135deg, #0f1d36, #040915); border: 1px solid rgba(56, 189, 248, 0.38);
    box-shadow: 0 8px 24px rgba(2, 132, 199, 0.28);
  }
  .brand-title { font-size: 21px; font-weight: 800; letter-spacing: -0.02em; }
  .brand-sub { font-size: 12px; color: var(--muted); }
  .status-cluster { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .pill {
    display: inline-flex; align-items: center; gap: 8px; padding: 8px 14px; border-radius: 999px;
    font-size: 12px; font-weight: 700; letter-spacing: 0.01em;
    background: var(--green-bg); color: #4ade80; border: 1px solid rgba(34, 197, 94, 0.35);
  }
  .pill .dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; box-shadow: 0 0 8px currentColor; }
  .pill.free { background: var(--amber-bg); color: #fbbf24; border-color: rgba(245, 158, 11, 0.4); }
  .pill.cooldown { background: var(--red-bg); color: #fca5a5; border-color: rgba(248, 113, 113, 0.4); }
  .pill.lock { background: rgba(239, 68, 68, 0.16); color: #fca5a5; border-color: rgba(248, 113, 113, 0.4); }

  /* Tabs */
  .tabs {
    display: flex; gap: 6px; padding: 6px; border-radius: 14px; background: rgba(15, 23, 42, 0.85);
    border: 1px solid var(--border); margin-bottom: 22px; overflow-x: auto;
  }
  .tab-btn {
    appearance: none; border: 1px solid transparent; background: transparent; color: var(--muted);
    padding: 9px 15px; border-radius: 10px; font-size: 13px; font-weight: 600; cursor: pointer;
    display: inline-flex; align-items: center; gap: 7px; white-space: nowrap; transition: all 0.18s ease;
  }
  .tab-btn:hover { color: var(--text); background: rgba(30, 41, 59, 0.65); }
  .tab-btn.active { background: linear-gradient(135deg, rgba(2, 132, 199, 0.32), rgba(56, 189, 248, 0.18)); color: #f8fafc; border-color: rgba(56, 189, 248, 0.45); }
  .tab-badge { font-size: 11px; padding: 1px 7px; border-radius: 999px; background: rgba(148, 163, 184, 0.2); color: #e2e8f0; }
  .tab-panel { display: none; animation: fadeIn 0.18s ease; }
  .tab-panel.active { display: block; }
  @keyframes fadeIn { from { opacity: 0; transform: translateY(4px); } to { opacity: 1; transform: translateY(0); } }

  /* Cards & Layout */
  .grid-2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 16px; margin-bottom: 16px; }
  .grid-3 { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 14px; margin-bottom: 16px; }
  .card {
    background: var(--card); border: 1px solid var(--border); border-radius: var(--radius);
    padding: 20px; backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
  }
  .card-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; margin-bottom: 14px; }
  .card h2 { margin: 0; font-size: 16px; font-weight: 700; letter-spacing: -0.01em; }
  .card-sub { font-size: 12px; color: var(--muted); margin-top: 2px; }
  .muted { color: var(--muted); font-size: 13px; }

  /* Focus Ring Hero */
  .hero-flex { display: flex; align-items: center; gap: 22px; flex-wrap: wrap; }
  .ring-wrap { position: relative; width: 156px; height: 156px; flex-shrink: 0; }
  .ring-wrap svg { width: 156px; height: 156px; transform: rotate(-90deg); }
  .ring-bg { fill: none; stroke: rgba(51, 65, 85, 0.7); stroke-width: 11; }
  .ring-fg { fill: none; stroke: url(#dfGrad); stroke-width: 11; stroke-linecap: round; transition: stroke-dashoffset 0.5s ease; }
  .ring-fg.warn { stroke: #f59e0b; }
  .ring-fg.danger { stroke: #ef4444; }
  .ring-center { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; }
  .ring-time { font-size: 24px; font-weight: 800; font-variant-numeric: tabular-nums; letter-spacing: -0.02em; }
  .ring-label { font-size: 11px; color: var(--muted); text-transform: uppercase; letter-spacing: 0.06em; margin-top: 2px; }
  .hero-info { flex: 1; min-width: 220px; }
  .hero-meta { display: flex; flex-wrap: wrap; gap: 8px; margin: 10px 0 14px; }
  .mini-chip { padding: 5px 10px; border-radius: 999px; background: var(--surface); border: 1px solid var(--border); font-size: 12px; color: #cbd5e1; }
  .mini-chip strong { color: #f8fafc; }

  /* KPI tiles */
  .kpi { background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 14px 16px; display: flex; justify-content: space-between; align-items: center; }
  .kpi .v { font-size: 24px; font-weight: 800; font-variant-numeric: tabular-nums; }
  .kpi .k { font-size: 12px; color: var(--muted); }
  .kpi .ico { font-size: 22px; opacity: 0.9; }

  /* Buttons & Inputs */
  .btn {
    appearance: none; padding: 10px 16px; border-radius: 11px; border: 1px solid var(--border-strong);
    background: var(--surface); color: var(--text); font-size: 13px; font-weight: 600; cursor: pointer;
    display: inline-flex; align-items: center; justify-content: center; gap: 7px; text-decoration: none;
    transition: all 0.16s ease;
  }
  .btn:hover:not(:disabled) { border-color: var(--accent); background: var(--surface-hover); }
  .btn.primary { background: linear-gradient(135deg, #0284c7, #0ea5e9); border-color: #38bdf8; color: #fff; }
  .btn.primary:hover:not(:disabled) { filter: brightness(1.08); }
  .btn.green { background: linear-gradient(135deg, #15803d, #22c55e); border-color: #4ade80; color: #fff; }
  .btn.amber { background: linear-gradient(135deg, #b45309, #f59e0b); border-color: #fbbf24; color: #fff; }
  .btn.danger { background: rgba(239, 68, 68, 0.18); border-color: rgba(248, 113, 113, 0.45); color: #fecaca; }
  .btn.sm { padding: 6px 11px; font-size: 12px; border-radius: 9px; }
  .btn:disabled { opacity: 0.45; cursor: not-allowed; }

  input[type="text"], input[type="password"], input[type="number"], select {
    width: 100%; padding: 10px 12px; border-radius: 11px; border: 1px solid var(--border-strong);
    background: rgba(15, 23, 42, 0.9); color: var(--text); font-size: 13px; outline: none;
    transition: border-color 0.15s ease;
  }
  input:focus, select:focus { border-color: var(--accent); }
  label.fld { display: block; font-size: 12px; font-weight: 600; color: var(--muted); margin-bottom: 5px; }

  /* Preset pills */
  .presets { display: flex; flex-wrap: wrap; gap: 6px; margin: 8px 0 12px; }
  .preset {
    padding: 5px 11px; border-radius: 999px; border: 1px solid var(--border-strong); background: var(--surface);
    color: #cbd5e1; font-size: 12px; font-weight: 600; cursor: pointer; transition: all 0.15s ease;
  }
  .preset:hover { border-color: var(--accent); color: #fff; }
  .preset.selected { background: var(--accent-bg); border-color: var(--accent); color: #38bdf8; }

  /* Modern Toggle Switch */
  .switch-row {
    display: flex; justify-content: space-between; align-items: center; gap: 14px;
    padding: 13px 14px; border-radius: 13px; background: var(--surface); border: 1px solid var(--border);
    transition: border-color 0.15s ease;
  }
  .switch-row:hover { border-color: var(--border-strong); }
  .switch-title { font-size: 13px; font-weight: 700; color: var(--text); }
  .switch-desc { font-size: 12px; color: var(--muted); margin-top: 2px; }
  .switch { position: relative; display: inline-block; width: 42px; height: 24px; flex-shrink: 0; }
  .switch input { opacity: 0; width: 0; height: 0; }
  .slider {
    position: absolute; inset: 0; cursor: pointer; background: rgba(71, 85, 105, 0.8);
    border-radius: 999px; transition: 0.2s;
  }
  .slider:before {
    position: absolute; content: ""; height: 18px; width: 18px; left: 3px; bottom: 3px;
    background: #fff; border-radius: 50%; transition: 0.2s;
  }
  .switch input:checked + .slider { background: #0ea5e9; }
  .switch input:checked + .slider:before { transform: translateX(18px); }

  /* Topic Pack Cards */
  .topics-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(195px, 1fr)); gap: 9px; margin-top: 12px; }
  .topic-card {
    display: flex; align-items: center; justify-content: space-between; gap: 8px;
    padding: 10px 12px; border-radius: 12px; background: var(--surface); border: 1px solid var(--border);
    font-size: 12px; font-weight: 600; color: #cbd5e1; cursor: pointer; transition: all 0.15s ease; user-select: none;
  }
  .topic-card.on { background: rgba(14, 165, 233, 0.14); border-color: rgba(56, 189, 248, 0.45); color: #f8fafc; }
  .topic-card .check { width: 18px; height: 18px; border-radius: 6px; border: 1px solid var(--border-strong); display: inline-flex; align-items: center; justify-content: center; font-size: 11px; flex-shrink: 0; }
  .topic-card.on .check { background: #0ea5e9; border-color: #38bdf8; color: #fff; }

  /* Tag Chips */
  .tag-input-row { display: flex; gap: 8px; margin-bottom: 10px; }
  .chips-wrap { display: flex; flex-wrap: wrap; gap: 7px; min-height: 28px; margin-bottom: 10px; }
  .chip {
    display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; border-radius: 999px;
    background: rgba(56, 189, 248, 0.15); border: 1px solid rgba(56, 189, 248, 0.35); color: #e0f2fe;
    font-size: 12px; font-weight: 600;
  }
  .chip.domain { background: rgba(239, 68, 68, 0.14); border-color: rgba(248, 113, 113, 0.35); color: #fecaca; }
  .chip button { appearance: none; border: none; background: transparent; color: inherit; font-size: 14px; line-height: 1; cursor: pointer; padding: 0 2px; opacity: 0.8; }
  .chip button:hover { opacity: 1; }
  .quick-label { font-size: 11px; color: var(--muted); margin-bottom: 5px; }

  /* Banners */
  .banner { padding: 13px 15px; border-radius: 13px; font-size: 13px; margin-bottom: 14px; border: 1px solid transparent; }
  .banner.red { background: var(--red-bg); border-color: rgba(248, 113, 113, 0.4); color: #fecaca; }
  .banner.amber { background: var(--amber-bg); border-color: rgba(245, 158, 11, 0.45); color: #fde68a; }

  /* Table */
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th, td { text-align: left; padding: 10px; border-bottom: 1px solid var(--border); }
  th { color: var(--muted); font-weight: 600; font-size: 11px; text-transform: uppercase; letter-spacing: 0.04em; }
  .tag { display: inline-block; padding: 2px 9px; border-radius: 999px; font-size: 11px; font-weight: 700; }
  .tag.allow { background: var(--green-bg); color: #4ade80; }
  .tag.block { background: var(--red-bg); color: #f87171; }

  /* Sticky Save Bar */
  .save-bar {
    position: fixed; left: 50%; bottom: 18px; transform: translateX(-50%) translateY(120px);
    width: min(920px, calc(100vw - 28px)); z-index: 1000;
    background: rgba(15, 23, 42, 0.96); border: 1px solid rgba(56, 189, 248, 0.55);
    border-radius: 16px; padding: 12px 16px; box-shadow: 0 20px 50px rgba(0, 0, 0, 0.65);
    backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px);
    display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
    transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .save-bar.show { transform: translateX(-50%) translateY(0); }
  .save-bar .sb-title { font-size: 13px; font-weight: 700; color: #38bdf8; margin-right: auto; }
  .save-bar input { width: 220px; margin: 0; }

  /* Toast */
  #toast {
    position: fixed; top: 18px; right: 18px; z-index: 1200;
    padding: 11px 16px; border-radius: 12px; font-size: 13px; font-weight: 600;
    background: #0f172a; border: 1px solid var(--border-strong); color: #f8fafc;
    box-shadow: 0 14px 35px rgba(0, 0, 0, 0.55);
    opacity: 0; transform: translateY(-10px); pointer-events: none; transition: all 0.22s ease;
  }
  #toast.show { opacity: 1; transform: translateY(0); }
  #toast.ok { border-color: rgba(34, 197, 94, 0.6); color: #86efac; }
  #toast.err { border-color: rgba(248, 113, 113, 0.6); color: #fecaca; }

  .msg { font-size: 12px; min-height: 18px; margin-top: 8px; }
  .msg.ok { color: #4ade80; }
  .msg.err { color: #f87171; }
  .row-2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  @media (max-width: 640px) { .row-2 { grid-template-columns: 1fr; } }
</style>
</head>
<body>
<div id="toast" role="status" aria-live="polite"></div>

<div class="app">
  <header class="topbar">
    <div class="brand">
      <div class="logo" aria-hidden="true">
        <svg viewBox="0 0 64 64" width="38" height="38" style="display:block;">
          <defs>
            <linearGradient id="brandG" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stop-color="#38bdf8" />
              <stop offset="1" stop-color="#22c55e" />
            </linearGradient>
          </defs>
          <path d="M32 8L52 15.5V34C52 44.5 42.5 52 32 56C21.5 52 12 44.5 12 34V15.5Z" fill="url(#brandG)" />
          <path d="M24.5 26.5L19 32L24.5 37.5M39.5 26.5L45 32L39.5 37.5M34.2 24.5L29.8 39.5" stroke="#fff" stroke-width="3.4" stroke-linecap="round" stroke-linejoin="round" fill="none" />
        </svg>
      </div>
      <div>
        <div class="brand-title">DevFocus OS</div>
        <div class="brand-sub">OS-Level YouTube Focus · Intervals · Website Blocker · All Browsers</div>
      </div>
    </div>
    <div class="status-cluster">
      <div id="lock-pill" class="pill lock" style="display:none;"><span class="dot"></span><span id="lock-pill-txt">Locked</span></div>
      <div id="mode-pill" class="pill"><span class="dot"></span><span id="mode-pill-txt">DevFocus Active</span></div>
    </div>
  </header>

  <!-- First-Run Master Password Setup -->
  <div id="setup-card" class="card" style="display:none;margin-bottom:18px;border-color:rgba(245,158,11,0.55);background:rgba(120,53,15,0.22);">
    <div class="card-head">
      <div>
        <h2>🔐 First-Run Setup: Create Master Password</h2>
        <div class="card-sub">Required (min 8 chars) to unlock extra time, edit focus rules, activate Commitment Lock, or uninstall.</div>
      </div>
    </div>
    <div class="row-2" style="margin-bottom:10px;">
      <div><label class="fld">Master Password</label><input id="setup-p1" type="password" placeholder="Create password (min 8 chars)" /></div>
      <div><label class="fld">Confirm Password</label><input id="setup-p2" type="password" placeholder="Confirm password" /></div>
    </div>
    <button id="setup-btn" class="btn primary">Lock With Master Password</button>
    <div id="setup-msg" class="msg"></div>
  </div>

  <!-- Navigation Tabs -->
  <nav class="tabs" role="tablist">
    <button class="tab-btn active" data-tab="overview">⚡ Overview</button>
    <button class="tab-btn" data-tab="topics">🎯 Topics &amp; YouTube <span id="badge-topics" class="tab-badge">15/15</span></button>
    <button class="tab-btn" data-tab="sites">🚫 Site Blocker <span id="badge-sites" class="tab-badge">ON</span></button>
    <button class="tab-btn" data-tab="limits">🔒 Limits &amp; Lock</button>
    <button class="tab-btn" data-tab="activity">📊 Activity <span id="badge-act" class="tab-badge">0</span></button>
  </nav>

  <!-- TAB 1: OVERVIEW -->
  <section id="tab-overview" class="tab-panel active">
    <div class="grid-2">
      <div class="card">
        <div class="card-head">
          <div>
            <h2>Focus &amp; Interval Status</h2>
            <div id="timer-sub" class="card-sub">Loading live state...</div>
          </div>
          <a href="https://www.youtube.com" target="_blank" rel="noopener" class="btn sm">Open YouTube ↗</a>
        </div>

        <div class="hero-flex">
          <div class="ring-wrap">
            <svg viewBox="0 0 140 140">
              <defs>
                <linearGradient id="dfGrad" x1="0%" y1="0%" x2="100%" y2="100%">
                  <stop offset="0%" stop-color="#38bdf8" />
                  <stop offset="100%" stop-color="#22c55e" />
                </linearGradient>
              </defs>
              <circle class="ring-bg" cx="70" cy="70" r="58"></circle>
              <circle id="ring-fg" class="ring-fg" cx="70" cy="70" r="58" stroke-dasharray="364.42" stroke-dashoffset="0"></circle>
            </svg>
            <div class="ring-center">
              <div id="timer-val" class="ring-time">--:--</div>
              <div id="ring-label" class="ring-label">Daily Left</div>
            </div>
          </div>

          <div class="hero-info">
            <div id="interval-sub" style="font-size:14px;font-weight:700;color:#38bdf8;">Current interval left: --</div>
            <div class="hero-meta">
              <span id="chip-rule" class="mini-chip">Max <strong>30m</strong> / interval · <strong>4h</strong> gap</span>
              <span id="chip-screens" class="mini-chip" style="display:none;">📺 <strong>0</strong> non-CS screens</span>
            </div>
            <div id="cooldown-banner" class="banner red" style="display:none;margin-bottom:12px;"></div>
            <button id="toggle-free-btn" class="btn amber" style="width:100%;">Start Free Mode Interval</button>
            <div id="free-msg" class="msg"></div>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <h2>Unlock Extra Time</h2>
            <div class="card-sub">Grant extra daily time with Master Password (disabled during Commitment Lock)</div>
          </div>
        </div>
        <div id="unlock-locked-banner" class="banner red" style="display:none;"></div>
        <div id="unlock-form">
          <label class="fld">Quick Duration</label>
          <div id="unlock-presets" class="presets">
            <button type="button" class="preset" data-mins="15">+15m</button>
            <button type="button" class="preset selected" data-mins="30">+30m</button>
            <button type="button" class="preset" data-mins="60">+60m</button>
            <button type="button" class="preset" data-mins="120">+120m</button>
          </div>
          <input id="unlock-mins" type="hidden" value="30" />
          <label class="fld">Master Password</label>
          <input id="unlock-pwd" type="password" placeholder="Enter Master Password" style="margin-bottom:12px;" />
          <button id="unlock-btn" class="btn primary" style="width:100%;">Unlock &amp; Start Free Mode</button>
          <div id="unlock-msg" class="msg"></div>
        </div>
      </div>
    </div>

    <div class="grid-3">
      <div class="kpi">
        <div><div id="stat-blocked" class="v" style="color:#f87171;">0</div><div class="k">Non-CS Videos Blocked</div></div>
        <div class="ico">🛡</div>
      </div>
      <div class="kpi">
        <div><div id="stat-allowed" class="v" style="color:#4ade80;">0</div><div class="k">CS / Dev Videos Allowed</div></div>
        <div class="ico">💻</div>
      </div>
      <div class="kpi">
        <div><div id="stat-ads" class="v" style="color:#38bdf8;">0</div><div class="k">YouTube Ads Stripped</div></div>
        <div class="ico">⚡</div>
      </div>
    </div>
  </section>

  <!-- TAB 2: TOPICS & YOUTUBE -->
  <section id="tab-topics" class="tab-panel">
    <div class="card" style="margin-bottom:16px;">
      <div class="card-head">
        <div>
          <h2>YouTube Experience Controls</h2>
          <div class="card-sub">Changes show a Save bar below — Master Password required to apply</div>
        </div>
      </div>
      <div class="grid-2" style="margin-bottom:0;">
        <div class="switch-row">
          <div><div class="switch-title">Block YouTube Shorts</div><div class="switch-desc">Hides Shorts shelves and blocks /shorts/* routes</div></div>
          <label class="switch"><input id="t-shorts" type="checkbox" checked /><span class="slider"></span></label>
        </div>
        <div class="switch-row">
          <div><div class="switch-title">Block YouTube Ads</div><div class="switch-desc">Strips video ads, ad endpoints, and promoted cards</div></div>
          <label class="switch"><input id="t-ads" type="checkbox" checked /><span class="slider"></span></label>
        </div>
        <div class="switch-row">
          <div><div class="switch-title">Filter Endscreen Suggestions</div><div class="switch-desc">Hides distracting endscreen tiles after videos</div></div>
          <label class="switch"><input id="t-endscreen" type="checkbox" checked /><span class="slider"></span></label>
        </div>
        <div class="switch-row">
          <div><div class="switch-title">Exclude Gaming &amp; Noise Collisions</div><div class="switch-desc">Blocks Minecraft Java, Taylor Swift, Rust gaming, etc.</div></div>
          <label class="switch"><input id="t-noise" type="checkbox" checked /><span class="slider"></span></label>
        </div>
        <div class="switch-row">
          <div><div class="switch-title">Show Floating Status Pill</div><div class="switch-desc">Draggable &amp; hideable status badge on YouTube</div></div>
          <label class="switch"><input id="t-pill" type="checkbox" checked /><span class="slider"></span></label>
        </div>
        <div class="switch-row">
          <div><div class="switch-title">Hide YouTube Comments</div><div class="switch-desc">Distraction-free watch page without comment threads</div></div>
          <label class="switch"><input id="t-comments" type="checkbox" /><span class="slider"></span></label>
        </div>
      </div>
    </div>

    <div class="card" style="margin-bottom:16px;">
      <div class="card-head">
        <div>
          <h2>15 Built-in CS &amp; Programming Topic Packs</h2>
          <div class="card-sub">Click any card to toggle a topic pack on or off</div>
        </div>
        <input id="topic-search" type="text" placeholder="Search topic packs..." style="width:210px;" />
      </div>
      <div id="topics-grid" class="topics-grid"></div>
    </div>

    <div class="grid-2">
      <div class="card">
        <div class="card-head"><div><h2>Custom Allowed Topics</h2><div class="card-sub">Allow extra subjects like Kafka, gRPC, or System Design</div></div></div>
        <div class="tag-input-row">
          <input id="custom-topic-input" type="text" placeholder="Type topic & press Enter..." />
          <button id="add-topic-btn" type="button" class="btn sm primary">+ Add</button>
        </div>
        <div id="custom-topics-chips" class="chips-wrap"></div>
        <div class="quick-label">Quick add:</div>
        <div id="quick-topics" class="presets" style="margin:0;"></div>
      </div>

      <div class="card">
        <div class="card-head"><div><h2>Trusted Channels Whitelist</h2><div class="card-sub">Always allow videos from your favorite educators</div></div></div>
        <div class="tag-input-row">
          <input id="custom-channel-input" type="text" placeholder="Type channel name & press Enter..." />
          <button id="add-channel-btn" type="button" class="btn sm primary">+ Add</button>
        </div>
        <div id="custom-channels-chips" class="chips-wrap"></div>
        <div class="quick-label">Quick add:</div>
        <div id="quick-channels" class="presets" style="margin:0;"></div>
      </div>
    </div>
  </section>

  <!-- TAB 3: OS SITE BLOCKER -->
  <section id="tab-sites" class="tab-panel">
    <div class="card" style="margin-bottom:16px;">
      <div class="card-head">
        <div>
          <h2>OS-Level Website Blocker</h2>
          <div class="card-sub">Enforced system-wide across all browsers &amp; Incognito via /etc/hosts + PAC</div>
        </div>
      </div>
      <div class="grid-3" style="margin-bottom:0;">
        <div class="switch-row" style="flex-direction:column;align-items:stretch;">
          <div style="display:flex;justify-content:space-between;align-items:center;">
            <div class="switch-title">📱 Social Media</div>
            <label class="switch"><input id="s-social" type="checkbox" checked /><span class="slider"></span></label>
          </div>
          <div class="switch-desc">Instagram, X/Twitter, Facebook, TikTok, Reddit, Snapchat, Threads, Quora</div>
        </div>
        <div class="switch-row" style="flex-direction:column;align-items:stretch;">
          <div style="display:flex;justify-content:space-between;align-items:center;">
            <div class="switch-title">🎬 OTT &amp; Streaming</div>
            <label class="switch"><input id="s-ott" type="checkbox" checked /><span class="slider"></span></label>
          </div>
          <div class="switch-desc">Netflix, Prime Video, Hotstar, JioCinema, SonyLIV, Zee5, Twitch, Hulu</div>
        </div>
        <div class="switch-row" style="flex-direction:column;align-items:stretch;">
          <div style="display:flex;justify-content:space-between;align-items:center;">
            <div class="switch-title">🎮 Distraction Portals</div>
            <label class="switch"><input id="s-distract" type="checkbox" checked /><span class="slider"></span></label>
          </div>
          <div class="switch-desc">9GAG, Cricbuzz, Dream11, Imgur, BuzzFeed, web gaming sites</div>
        </div>
      </div>
    </div>

    <div class="card">
      <div class="card-head">
        <div>
          <h2>Custom Blocked Domains</h2>
          <div class="card-sub">Block any additional distracting website (cannot be removed while Commitment Lock is active)</div>
        </div>
      </div>
      <div class="tag-input-row">
        <input id="custom-domain-input" type="text" placeholder="e.g. news.ycombinator.com or espn.com" />
        <button id="add-domain-btn" type="button" class="btn sm danger">+ Block Domain</button>
      </div>
      <div id="custom-domains-chips" class="chips-wrap"></div>
    </div>
  </section>

  <!-- TAB 4: LIMITS & COMMITMENT LOCK -->
  <section id="tab-limits" class="tab-panel">
    <div class="card" style="margin-bottom:16px;">
      <div class="card-head">
        <div>
          <h2>Interval, Cooldown &amp; Daily Pool Rules</h2>
          <div class="card-sub">Free Mode is split into bounded intervals separated by a mandatory cooldown gap</div>
        </div>
      </div>
      <div class="row-2" style="margin-bottom:14px;">
        <div>
          <label class="fld">Daily Total Non-CS Allowance (minutes)</label>
          <input id="cfg-limit" type="number" min="0" max="720" value="120" />
          <div class="presets" data-target="cfg-limit">
            <button type="button" class="preset" data-val="60">1h</button>
            <button type="button" class="preset" data-val="90">1.5h</button>
            <button type="button" class="preset" data-val="120">2h (Default)</button>
          </div>
        </div>
        <div>
          <label class="fld">Max Duration Per Single Interval (minutes)</label>
          <input id="cfg-interval" type="number" min="5" max="240" value="30" />
          <div class="presets" data-target="cfg-interval">
            <button type="button" class="preset" data-val="15">15m</button>
            <button type="button" class="preset" data-val="30">30m (Default)</button>
            <button type="button" class="preset" data-val="45">45m</button>
            <button type="button" class="preset" data-val="60">60m</button>
          </div>
        </div>
      </div>
      <div class="row-2">
        <div>
          <label class="fld">Minimum Gap Between Intervals (minutes)</label>
          <input id="cfg-cooldown" type="number" min="15" max="1440" value="240" />
          <div class="presets" data-target="cfg-cooldown">
            <button type="button" class="preset" data-val="120">2h</button>
            <button type="button" class="preset" data-val="240">4h (Default)</button>
            <button type="button" class="preset" data-val="360">6h</button>
          </div>
        </div>
        <div>
          <label class="fld">Auto-Pause Free Mode After Idle (minutes)</label>
          <input id="cfg-idle" type="number" min="1" max="120" value="5" />
          <div class="presets" data-target="cfg-idle">
            <button type="button" class="preset" data-val="3">3m</button>
            <button type="button" class="preset" data-val="5">5m (Default)</button>
            <button type="button" class="preset" data-val="10">10m</button>
          </div>
        </div>
      </div>
    </div>

    <div class="grid-2">
      <div class="card" style="border-color:rgba(245,158,11,0.42);">
        <div class="card-head">
          <div>
            <h2>🔒 Dynamic Commitment Lock</h2>
            <div id="commit-status" class="card-sub">Prevents timer resets, extra-time unlocks, rule weakening, and uninstall — even with Master Password.</div>
          </div>
        </div>
        <label class="fld">Lock Duration (days, 1–365)</label>
        <div class="presets" data-target="commit-days">
          <button type="button" class="preset" data-val="7">7d</button>
          <button type="button" class="preset" data-val="14">14d</button>
          <button type="button" class="preset selected" data-val="30">30d</button>
          <button type="button" class="preset" data-val="60">60d</button>
          <button type="button" class="preset" data-val="90">90d</button>
        </div>
        <div class="row-2" style="margin-bottom:10px;">
          <input id="commit-days" type="number" min="1" max="365" value="30" />
          <input id="commit-pwd" type="password" placeholder="Master Password" />
        </div>
        <label style="display:flex;align-items:center;gap:8px;font-size:12px;color:#cbd5e1;margin-bottom:12px;cursor:pointer;">
          <input id="commit-confirm" type="checkbox" style="width:auto;" />
          I understand this lock CANNOT be removed or shortened early, even with my Master Password.
        </label>
        <button id="commit-btn" class="btn amber" style="width:100%;">Activate Commitment Lock</button>
        <div id="commit-msg" class="msg"></div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <h2>🔑 Change Master Password</h2>
            <div class="card-sub">Stored as PBKDF2-HMAC-SHA256 (600,000 iterations) in root-only storage</div>
          </div>
        </div>
        <label class="fld">Current Master Password</label>
        <input id="pw-cur" type="password" placeholder="Current password" style="margin-bottom:10px;" />
        <label class="fld">New Master Password (min 8 characters)</label>
        <input id="pw-new" type="password" placeholder="New password" style="margin-bottom:12px;" />
        <button id="pw-btn" class="btn" style="width:100%;">Update Master Password</button>
        <div id="pw-msg" class="msg"></div>
      </div>
    </div>
  </section>

  <!-- TAB 5: LIVE ACTIVITY -->
  <section id="tab-activity" class="tab-panel">
    <div class="card">
      <div class="card-head">
        <div>
          <h2>Recent YouTube Filtering Activity</h2>
          <div class="card-sub">Live audit of allowed CS videos and blocked distractions</div>
        </div>
        <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
          <div id="act-filters" class="presets" style="margin:0;">
            <button type="button" class="preset selected" data-f="all">All</button>
            <button type="button" class="preset" data-f="block">Blocked</button>
            <button type="button" class="preset" data-f="allow">Allowed</button>
          </div>
          <input id="act-search" type="text" placeholder="Filter videos..." style="width:180px;" />
        </div>
      </div>
      <table>
        <thead><tr><th>Time</th><th>Status</th><th>Video / Title</th><th>Channel</th><th>Rule Match</th></tr></thead>
        <tbody id="log-body"><tr><td colspan="5" class="muted">No YouTube video checks yet today.</td></tr></tbody>
      </table>
    </div>
  </section>
</div>

<!-- Sticky Unsaved Changes Bar -->
<div id="save-bar" class="save-bar">
  <div class="sb-title">● Unsaved settings changes</div>
  <input id="cfg-pwd" type="password" placeholder="Master Password to save" />
  <button id="reset-cfg-btn" type="button" class="btn sm">Discard</button>
  <button id="save-cfg-btn" type="button" class="btn sm primary">Save Changes</button>
</div>

<script>
(function () {
  var API = '__API_PREFIX__';
  var builtinTopics = [];
  var currentStatus = null;
  var formPopulated = false;
  var dirty = false;
  var pollTimer = null;
  var actFilter = 'all';

  // Local editable state for interactive chips & topic cards
  var disabledTopicSet = {};
  var customTopicsList = [];
  var trustedChannelsList = [];
  var customDomainsList = [];

  var QUICK_TOPICS = ['Kafka', 'Microservices', 'Redis', 'PostgreSQL', 'gRPC', 'Spring AI', 'Golang', 'GraphQL', 'WebRTC', 'LangChain'];
  var QUICK_CHANNELS = ['ByteByteGo', 'NeetCode', 'Fireship', 'Hussein Nasser', 'Telusko', 'take U forward', 'Java Brains', 'Amigoscode'];

  function showToast(text, kind) {
    var el = document.getElementById('toast');
    el.textContent = text;
    el.className = 'show ' + (kind || '');
    clearTimeout(el.__t);
    el.__t = setTimeout(function () { el.className = ''; }, 3200);
  }

  function markDirty(val) {
    dirty = Boolean(val);
    document.getElementById('save-bar').classList.toggle('show', dirty);
  }

  // Tabs navigation
  document.querySelectorAll('.tab-btn').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var target = btn.getAttribute('data-tab');
      document.querySelectorAll('.tab-btn').forEach(function (b) { b.classList.toggle('active', b === btn); });
      document.querySelectorAll('.tab-panel').forEach(function (p) { p.classList.toggle('active', p.id === 'tab-' + target); });
    });
  });

  // Unlock duration presets
  document.querySelectorAll('#unlock-presets .preset').forEach(function (p) {
    p.addEventListener('click', function () {
      document.querySelectorAll('#unlock-presets .preset').forEach(function (x) { x.classList.remove('selected'); });
      p.classList.add('selected');
      document.getElementById('unlock-mins').value = p.getAttribute('data-mins');
    });
  });

  // Numeric input presets (Limits & Lock)
  document.querySelectorAll('.presets[data-target]').forEach(function (group) {
    var targetId = group.getAttribute('data-target');
    group.querySelectorAll('.preset').forEach(function (p) {
      p.addEventListener('click', function () {
        var inp = document.getElementById(targetId);
        inp.value = p.getAttribute('data-val');
        group.querySelectorAll('.preset').forEach(function (x) { x.classList.toggle('selected', x === p); });
        if (targetId !== 'commit-days') markDirty(true);
      });
    });
  });

  // Activity filter pills
  document.querySelectorAll('#act-filters .preset').forEach(function (p) {
    p.addEventListener('click', function () {
      actFilter = p.getAttribute('data-f');
      document.querySelectorAll('#act-filters .preset').forEach(function (x) { x.classList.toggle('selected', x === p); });
      if (currentStatus) renderActivity(currentStatus.recentActivity || []);
    });
  });
  document.getElementById('act-search').addEventListener('input', function () {
    if (currentStatus) renderActivity(currentStatus.recentActivity || []);
  });
  document.getElementById('topic-search').addEventListener('input', function () {
    renderTopicsGrid();
  });

  function fmtHMS(sec) {
    sec = Math.max(0, Math.floor(sec || 0));
    var h = Math.floor(sec / 3600);
    var m = Math.floor((sec % 3600) / 60);
    var s = sec % 60;
    return String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0') + ':' + String(s).padStart(2, '0');
  }

  function renderChipList(containerId, items, isDomain, onRemove) {
    var box = document.getElementById(containerId);
    box.textContent = '';
    if (!items.length) {
      var empty = document.createElement('span');
      empty.className = 'muted';
      empty.style.fontSize = '12px';
      empty.textContent = isDomain ? 'No custom domains added yet.' : 'None added yet.';
      box.appendChild(empty);
      return;
    }
    items.forEach(function (val, idx) {
      var chip = document.createElement('span');
      chip.className = isDomain ? 'chip domain' : 'chip';
      var txt = document.createElement('span');
      txt.textContent = val;
      var rm = document.createElement('button');
      rm.type = 'button';
      rm.textContent = '×';
      rm.title = 'Remove ' + val;
      rm.addEventListener('click', function () { onRemove(idx); });
      chip.appendChild(txt);
      chip.appendChild(rm);
      box.appendChild(chip);
    });
  }

  function renderQuickSuggestions(containerId, items, onAdd) {
    var box = document.getElementById(containerId);
    box.textContent = '';
    items.forEach(function (label) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'preset';
      btn.textContent = '+ ' + label;
      btn.addEventListener('click', function () { onAdd(label); });
      box.appendChild(btn);
    });
  }

  function addUnique(list, val) {
    val = String(val || '').trim();
    if (!val) return false;
    if (list.some(function (x) { return x.toLowerCase() === val.toLowerCase(); })) return false;
    list.push(val);
    return true;
  }

  function renderAllChips() {
    renderChipList('custom-topics-chips', customTopicsList, false, function (i) {
      customTopicsList.splice(i, 1); renderAllChips(); markDirty(true);
    });
    renderChipList('custom-channels-chips', trustedChannelsList, false, function (i) {
      trustedChannelsList.splice(i, 1); renderAllChips(); markDirty(true);
    });
    renderChipList('custom-domains-chips', customDomainsList, true, function (i) {
      customDomainsList.splice(i, 1); renderAllChips(); markDirty(true);
    });
  }

  function bindTagAdder(inputId, btnId, getList) {
    function doAdd() {
      var inp = document.getElementById(inputId);
      var parts = inp.value.split(',').map(function (s) { return s.trim(); }).filter(Boolean);
      var added = false;
      parts.forEach(function (p) { if (addUnique(getList(), p)) added = true; });
      if (added) { inp.value = ''; renderAllChips(); markDirty(true); }
    }
    document.getElementById(btnId).addEventListener('click', doAdd);
    document.getElementById(inputId).addEventListener('keydown', function (e) {
      if (e.key === 'Enter') { e.preventDefault(); doAdd(); }
    });
  }
  bindTagAdder('custom-topic-input', 'add-topic-btn', function () { return customTopicsList; });
  bindTagAdder('custom-channel-input', 'add-channel-btn', function () { return trustedChannelsList; });
  bindTagAdder('custom-domain-input', 'add-domain-btn', function () { return customDomainsList; });

  renderQuickSuggestions('quick-topics', QUICK_TOPICS, function (v) {
    if (addUnique(customTopicsList, v)) { renderAllChips(); markDirty(true); }
  });
  renderQuickSuggestions('quick-channels', QUICK_CHANNELS, function (v) {
    if (addUnique(trustedChannelsList, v)) { renderAllChips(); markDirty(true); }
  });

  function renderTopicsGrid() {
    var grid = document.getElementById('topics-grid');
    var q = (document.getElementById('topic-search').value || '').trim().toLowerCase();
    grid.textContent = '';
    var enabledCount = 0;
    builtinTopics.forEach(function (t) {
      var on = !disabledTopicSet[t.id];
      if (on) enabledCount++;
      if (q && t.name.toLowerCase().indexOf(q) === -1) return;
      var card = document.createElement('div');
      card.className = on ? 'topic-card on' : 'topic-card';
      var lbl = document.createElement('span');
      lbl.textContent = t.name;
      var chk = document.createElement('span');
      chk.className = 'check';
      chk.textContent = on ? '✓' : '';
      card.appendChild(lbl);
      card.appendChild(chk);
      card.addEventListener('click', function () {
        if (disabledTopicSet[t.id]) delete disabledTopicSet[t.id];
        else disabledTopicSet[t.id] = true;
        renderTopicsGrid();
        markDirty(true);
      });
      grid.appendChild(card);
    });
    document.getElementById('badge-topics').textContent = enabledCount + '/' + builtinTopics.length;
  }

  // Track switch & numeric edits -> show sticky save bar
  ['t-shorts', 't-endscreen', 't-comments', 't-ads', 't-noise', 't-pill', 's-social', 's-ott', 's-distract', 'cfg-limit', 'cfg-interval', 'cfg-cooldown', 'cfg-idle'].forEach(function (id) {
    document.getElementById(id).addEventListener('change', function () { markDirty(true); });
  });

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
    disabledTopicSet = {};
    (f.disabledBuiltinTopics || []).forEach(function (id) { disabledTopicSet[id] = true; });
    customTopicsList = (f.customTopics || []).filter(function (x) { return x.enabled; }).map(function (x) { return x.label; });
    trustedChannelsList = (f.trustedChannels || []).filter(function (x) { return x.enabled; }).map(function (x) { return x.name; });

    var sites = s.sites || {};
    document.getElementById('s-social').checked = sites.blockSocialMedia !== false;
    document.getElementById('s-ott').checked = sites.blockOtt !== false;
    document.getElementById('s-distract').checked = sites.blockDistractions !== false;
    customDomainsList = (sites.customBlockedDomains || []).slice();

    renderTopicsGrid();
    renderAllChips();
    formPopulated = true;
    markDirty(false);
  }

  function renderActivity(list) {
    var q = (document.getElementById('act-search').value || '').trim().toLowerCase();
    var filtered = list.filter(function (item) {
      if (actFilter === 'allow' && !item.allow) return false;
      if (actFilter === 'block' && item.allow) return false;
      if (q) {
        var hay = ((item.title || '') + ' ' + (item.channel || '') + ' ' + (item.reason || '')).toLowerCase();
        if (hay.indexOf(q) === -1) return false;
      }
      return true;
    });
    document.getElementById('badge-act').textContent = String(list.length);
    var tbody = document.getElementById('log-body');
    tbody.textContent = '';
    if (!filtered.length) {
      var tr = document.createElement('tr');
      var td = document.createElement('td');
      td.colSpan = 5; td.className = 'muted';
      td.textContent = list.length ? 'No matching activity entries.' : 'No YouTube video checks yet today.';
      tr.appendChild(td); tbody.appendChild(tr);
      return;
    }
    filtered.forEach(function (item) {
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

  function renderStatus(s) {
    currentStatus = s;
    document.getElementById('setup-card').style.display = s.passwordConfigured ? 'none' : 'block';
    var isFree = !s.filteringActive;
    var cd = s.cooldownRemainingSeconds || 0;
    var pill = document.getElementById('mode-pill');
    var pillTxt = document.getElementById('mode-pill-txt');
    if (isFree) {
      pill.className = 'pill free';
      pillTxt.textContent = s.timerTicking ? 'Free Mode Counting Down' : 'Free Mode (Paused)';
    } else if (cd > 0) {
      pill.className = 'pill cooldown';
      pillTxt.textContent = 'Cooldown ' + fmtHMS(cd);
    } else {
      pill.className = 'pill';
      pillTxt.textContent = 'DevFocus Active (Strict)';
    }

    var lockPill = document.getElementById('lock-pill');
    if (s.commitmentLocked) {
      lockPill.style.display = 'inline-flex';
      document.getElementById('lock-pill-txt').textContent = '🔒 Locked (' + Math.ceil((s.commitmentRemainingSeconds || 0) / 86400) + 'd)';
    } else {
      lockPill.style.display = 'none';
    }

    // Ring & Hero Display
    var C = 364.42;
    var ring = document.getElementById('ring-fg');
    var ringVal = document.getElementById('timer-val');
    var ringLbl = document.getElementById('ring-label');
    var ratio = 1;
    ring.className = 'ring-fg';
    if (cd > 0) {
      ringVal.textContent = fmtHMS(cd);
      ringLbl.textContent = 'Cooldown';
      ratio = s.cooldownGapSeconds > 0 ? Math.min(1, cd / s.cooldownGapSeconds) : 1;
      ring.className = 'ring-fg danger';
    } else if (isFree) {
      ringVal.textContent = fmtHMS(s.intervalRemainingSeconds);
      ringLbl.textContent = 'Interval Left';
      ratio = s.intervalDurationSeconds > 0 ? Math.min(1, (s.intervalRemainingSeconds || 0) / s.intervalDurationSeconds) : 1;
      ring.className = ratio < 0.25 ? 'ring-fg danger' : 'ring-fg warn';
    } else {
      ringVal.textContent = fmtHMS(s.remainingSeconds);
      ringLbl.textContent = 'Daily Pool';
      ratio = s.totalBudgetSeconds > 0 ? Math.min(1, (s.remainingSeconds || 0) / s.totalBudgetSeconds) : 0;
      if (ratio < 0.2) ring.className = 'ring-fg danger';
    }
    ring.setAttribute('stroke-dashoffset', String((C * (1 - Math.max(0, ratio))).toFixed(1)));

    var usedMin = Math.floor((s.usedSeconds || 0) / 60);
    var totalMin = Math.floor((s.totalBudgetSeconds || 7200) / 60);
    document.getElementById('timer-sub').textContent = 'Used ' + usedMin + 'm of ' + totalMin + 'm today (' + s.date + ')';
    document.getElementById('interval-sub').textContent = 'Current interval left: ' + fmtHMS(s.intervalRemainingSeconds) + ' · Daily left: ' + fmtHMS(s.remainingSeconds);

    var intMaxMin = Math.round((s.intervalDurationSeconds || 1800) / 60);
    var cdHours = ((s.cooldownGapSeconds || 14400) / 3600).toFixed(1).replace(/\.0$/, '');
    var chipRule = document.getElementById('chip-rule');
    chipRule.textContent = 'Max ' + intMaxMin + 'm / interval · ' + cdHours + 'h min gap';

    var chipScreens = document.getElementById('chip-screens');
    if ((s.activeNonDevTabs || 0) > 0) {
      chipScreens.style.display = 'inline-block';
      chipScreens.textContent = '📺 ' + s.activeNonDevTabs + ' screen' + (s.activeNonDevTabs > 1 ? 's' : '') + ' playing non-CS';
    } else {
      chipScreens.style.display = 'none';
    }

    var cdBanner = document.getElementById('cooldown-banner');
    if (cd > 0) {
      cdBanner.style.display = 'block';
      cdBanner.textContent = '⏳ Mandatory Cooldown Active — Next Free Mode interval unlocks in ' + fmtHMS(cd);
    } else {
      cdBanner.style.display = 'none';
    }

    var btn = document.getElementById('toggle-free-btn');
    if (isFree) {
      btn.textContent = 'Stop Free Mode → Back to DevFocus';
      btn.className = 'btn green';
      btn.disabled = false;
    } else if (cd > 0) {
      btn.textContent = 'Cooldown Active (' + fmtHMS(cd) + ')';
      btn.className = 'btn';
      btn.disabled = true;
    } else if (s.remainingSeconds > 0) {
      btn.textContent = 'Start Free Mode Interval (' + Math.ceil((s.intervalRemainingSeconds || 0) / 60) + 'm)';
      btn.className = 'btn amber';
      btn.disabled = false;
    } else {
      btn.textContent = s.commitmentLocked ? 'Daily Limit Exhausted (Locked 🔒)' : 'Daily Limit Exhausted (Unlock →)';
      btn.className = 'btn';
      btn.disabled = true;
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

    var sites = s.sites || {};
    var activeCats = (sites.blockSocialMedia !== false ? 1 : 0) + (sites.blockOtt !== false ? 1 : 0) + (sites.blockDistractions !== false ? 1 : 0);
    document.getElementById('badge-sites').textContent = activeCats + '/3';

    document.getElementById('stat-blocked').textContent = s.videosBlockedToday || 0;
    document.getElementById('stat-allowed').textContent = s.videosAllowedToday || 0;
    document.getElementById('stat-ads').textContent = s.adsBlockedToday || 0;

    renderActivity(s.recentActivity || []);
    if (!formPopulated && builtinTopics.length) populateForm(s);
  }

  // Adaptive, visibility-aware polling (0 CPU when Dashboard tab is hidden!)
  function schedulePoll() {
    clearTimeout(pollTimer);
    var delay = (currentStatus && !currentStatus.filteringActive) ? 1500 : 8000;
    pollTimer = setTimeout(function () {
      if (document.hidden) { schedulePoll(); return; }
      refresh();
    }, delay);
  }

  function refresh() {
    fetch(API + '/status')
      .then(function (r) { return r.json(); })
      .then(function (s) { renderStatus(s); schedulePoll(); })
      .catch(function () { schedulePoll(); });
  }

  document.addEventListener('visibilitychange', function () {
    if (!document.hidden) refresh();
  });

  fetch(API + '/rules').then(function (r) { return r.json(); }).then(function (d) {
    builtinTopics = d.builtinTopics || [];
    if (d.status) renderStatus(d.status);
    schedulePoll();
  });

  // Actions
  document.getElementById('toggle-free-btn').addEventListener('click', function () {
    var msg = document.getElementById('free-msg');
    msg.textContent = '';
    var ep = (currentStatus && !currentStatus.filteringActive) ? '/free/stop' : '/free/start';
    fetch(API + ep, { method: 'POST', headers: { 'X-DevFocus-Client': '1' } })
      .then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; showToast(res.d.error || 'Failed', 'err'); return; }
        renderStatus(res.d);
        schedulePoll();
        showToast(res.d.filteringActive ? 'Back to strict DevFocus Mode!' : 'Free Mode interval started!', 'ok');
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
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Unlock failed'; showToast(res.d.error || 'Unlock failed', 'err'); return; }
        document.getElementById('unlock-pwd').value = '';
        msg.className = 'msg ok'; msg.textContent = 'Unlocked! Extra time granted.';
        showToast('Extra time unlocked!', 'ok');
        renderStatus(res.d); schedulePoll();
      });
  });

  document.getElementById('commit-btn').addEventListener('click', function () {
    var msg = document.getElementById('commit-msg');
    msg.textContent = '';
    if (!document.getElementById('commit-confirm').checked) {
      msg.className = 'msg err'; msg.textContent = 'Please check the confirmation box first.'; return;
    }
    var days = Number(document.getElementById('commit-days').value || 30);
    fetch(API + '/commitment-lock', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
      body: JSON.stringify({ password: document.getElementById('commit-pwd').value, days: days })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; showToast(res.d.error || 'Failed', 'err'); return; }
        document.getElementById('commit-pwd').value = '';
        document.getElementById('commit-confirm').checked = false;
        msg.className = 'msg ok'; msg.textContent = 'Commitment Lock active until ' + res.d.commitmentLockedUntil + '!';
        showToast('Commitment Lock activated!', 'ok');
        renderStatus(res.d);
      });
  });

  document.getElementById('reset-cfg-btn').addEventListener('click', function () {
    if (currentStatus) populateForm(currentStatus);
    document.getElementById('cfg-pwd').value = '';
    showToast('Unsaved changes discarded');
  });

  document.getElementById('save-cfg-btn').addEventListener('click', function () {
    var disabled = Object.keys(disabledTopicSet);
    var customTopics = customTopicsList.map(function (s) { return { id: s.toLowerCase(), label: s, enabled: true }; });
    var trustedChannels = trustedChannelsList.map(function (s) { return { id: s.toLowerCase(), name: s, enabled: true }; });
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
          customBlockedDomains: customDomainsList
        }
      })
    }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
      .then(function (res) {
        if (!res.ok) { showToast(res.d.error || 'Save failed', 'err'); return; }
        document.getElementById('cfg-pwd').value = '';
        formPopulated = false;
        renderStatus(res.d);
        showToast('Settings saved & applied live!', 'ok');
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
        showToast('Master Password configured!', 'ok');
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
        if (!res.ok) { msg.className = 'msg err'; msg.textContent = res.d.error || 'Failed'; showToast(res.d.error || 'Failed', 'err'); return; }
        document.getElementById('pw-cur').value = '';
        document.getElementById('pw-new').value = '';
        msg.className = 'msg ok'; msg.textContent = 'Master Password updated!';
        showToast('Master Password updated!', 'ok');
      });
  });
})();
</script>
</body>
</html>
`
