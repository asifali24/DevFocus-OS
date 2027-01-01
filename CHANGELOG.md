# Changelog

All notable changes to **DevFocus OS** are documented in this file so any release or feature branch can be cleanly audited or reverted if needed.

---

## [2.1.2] — Branch `feature/v2.1-low-cpu-and-modern-ui`

### Added
- **Custom Retina macOS App Icon & Dashboard Vector Branding** (`macos-app/AppIcon.icns`, `macos-app/Info.plist`, `packaging/macos/build-installer.sh`, `internal/web/dashboard.go`):
  - Added full-resolution (`16×16` to `512×512@2x`) squircle shield + `</>` macOS app icon (`AppIcon.icns`) bundled into `/Applications/DevFocus OS.app` so DevFocus OS displays a crisp custom icon in Finder, Spotlight, Applications, Login Items, and dialogs.
  - Added matching inline SVG vector logo and browser tab favicon in the Control Center Dashboard.

---

## [2.1.1] — Branch `feature/v2.1-low-cpu-and-modern-ui`

### Fixed
- **macOS Boot Auto-Start Reliability** (`internal/macos/system.go`, `packaging/macos/scripts/postinstall`, `packaging/macos/build-installer.sh`, `macos-app/main.swift`):
  - Added `<key>AssociatedBundleIdentifiers</key><string>com.asif.devfocus-os.ui</string>` to both LaunchDaemon and LaunchAgent plists, signed `/usr/local/bin/devfocus-os` with identifier `com.asif.devfocus-os` (replacing `a.out`), stripped `com.apple.quarantine`, and added explicit `launchctl enable` so macOS Login Items groups DevFocus OS cleanly under **DevFocus OS** instead of **Unknown Developer**.
  - Added a 1-click **"Fix Auto-Start: Open Login Items Settings..."** shortcut in the Menu Bar whenever the daemon is Offline.
- **Instant Browser PAC Pickup After Boot / Settings Change** (`internal/macos/system.go`, `cmd/devfocus-os/main.go`):
  - Added `RefreshAutoProxy` (one-time `off` → `on` PAC re-broadcast on daemon startup and blocked-site updates) so Chrome/Safari/Arc windows opened before the daemon starts immediately drop stale cached `DIRECT` / HTTP/3 QUIC state and load `/proxy.pac` without requiring a browser restart.

---

## [2.1.0] — Branch `feature/v2.1-low-cpu-and-modern-ui` (branched from `feature/v2-intervals-lock-site-blocker`)

### Performance & Battery Optimizations (Zero Functionality Loss)
- **Zero-Fork Proxy & `/etc/hosts` Watchdog** (`internal/macos/system.go`, `cmd/devfocus-os/main.go`): Replaced the 5-second `networksetup` polling loop (~9,360 child processes/hour) with lightweight 3-second `os.Stat()` signature checks on `/Library/Preferences/SystemConfiguration/preferences.plist` and `/etc/hosts` (0 subprocesses/hour when unchanged, faster 3s tamper recovery).
- **Adaptive Daemon Ticker** (`internal/state/store.go`, `cmd/devfocus-os/main.go`): Ticks every `1s` only during active Free Mode and idle-sleeps `15s` in strict DevFocus Mode.
- **Ultra-Light Swift Menu Bar App** (`macos-app/main.swift`): Added diff-based rendering + SF Symbol icon cache (eliminates redundant AppKit redraws), adaptive polling (`1s` active Free Mode / `5s` paused or cooldown / `15s` strict DevFocus with timer coalescing tolerance + instant refresh on `menuWillOpen`), and full `WKWebView` teardown on Settings close (`windowWillClose`, freeing ~40–60 MB RAM & killing background WebKit CPU).
- **Event-Driven YouTube Injected Script** (`internal/proxy/inject.go`): Replaced continuous `500ms` full-DOM & ad polling loops with a 0ms `play`/`loadedmetadata` video stop listener, targeted `#movie_player` class observer for ads, adaptive status sync (`2.5s` Free Mode / `12s` strict DevFocus / paused when tab hidden), and visibility-aware Dashboard polling.

### Interactive Modern Control Center Dashboard (`internal/web/dashboard.go`, `internal/web/server.go`)
- Split into **5 clean, intuitive tabs**: **Overview**, **Topics & YouTube**, **Site Blocker**, **Limits & Lock**, and **Activity**.
- Added an animated **SVG Circular Focus Ring** showing live Interval / Cooldown / Daily Pool status, active multi-screen indicator, and 1-click primary action.
- Added modern pill toggle switches, **searchable 15 CS Topic Pack cards**, **interactive removable Tag Chips** for Custom Topics, Trusted Channels, and Custom Blocked Domains, 1-click duration presets (`15m`/`30m`/`4h`/`7d`/`30d`/`90d`), live filterable Activity Log, **sticky Unsaved Changes save bar**, and toast notifications.
- Maintained **0 `innerHTML`** (strict XSS/CSP safety) and **0 hidden adult/porn terms** in Dashboard UI/API.

---

## [2.0.0] — Branch `feature/v2-intervals-lock-site-blocker`

### Added
1. **Draggable & Hideable Floating YouTube Pill** (`internal/proxy/inject.go`)
   - Drag the `#dfos-status-pill` anywhere on the screen (`pointerdown`/`pointermove`/`pointerup`), clamped inside the viewport and persisted in `localStorage`.
   - Click `×` on the pill to hide it into a tiny semi-transparent corner restore button (`🛡`); click `🛡` anytime to bring it back.
   - Displays current interval remaining, daily pool remaining, 4-hour cooldown countdown, and multi-screen active indicator.
2. **Interval-Based Free Mode with 4-Hour Mandatory Cooldown** (`internal/state/store.go`, `internal/web/server.go`, `macos-app/main.swift`)
   - Prevents burning the entire 2-hour daily allowance in one session.
   - Default **30 minutes max per interval** (`intervalDurationSeconds = 1800`) followed by a mandatory **4-hour minimum cooldown gap** (`cooldownGapSeconds = 14400`) before the next interval can start.
   - Survives daemon restarts, midnight rollovers, and system clock rollbacks.
3. **Dynamic Commitment Lock (Default 30 Days)** (`internal/state/store.go`, `internal/web/server.go`, `cmd/devfocus-os/main.go`)
   - Activate for 1–365 days (default 30 days) via Dashboard or `devfocus-os lock --days 30`.
   - Once active, **even WITH the Master Password**, you cannot reset timers, unlock extra time, increase daily/interval limits, shorten the 4-hour cooldown, unhide Shorts, add custom topics/trusted channels, unblock websites, or run `sudo devfocus-os uninstall` until the lock expires.
   - Lock can only be extended (never shortened) and resists daemon restarts and clock rollbacks.
4. **Immediate Stop of Playing Non-CS Videos on Interval / Daily Limit End** (`internal/proxy/inject.go`)
   - The instant an interval cap or daily allowance ends, any playing non-CS video or Short is immediately paused/muted and replaced with a fullscreen countdown overlay — without interrupting CS/programming videos.
5. **Multi-Screen / Multi-Tab Non-CS Playback Tracking** (`internal/state/store.go`, `internal/proxy/inject.go`, `internal/web/server.go`)
   - Each browser tab generates a persistent `tabId` (`sessionStorage`) and reports active video playback even when on a secondary monitor or background tab.
   - If *any* screen/tab is playing a non-CS video, the timer counts down at **1x real time** (never double-counted, and a CS video on screen 1 never pauses a non-CS video playing on screen 2).
   - Bounded to 64 tracked tabs with 18s stale pruning to prevent memory exhaustion.
6. **OS-Level Website Blocker (Social Media, OTT, Distractions & Built-In Restricted Content)** (`internal/blocker/*`, `internal/proxy/proxy.go`, `internal/web/server.go`, `cmd/devfocus-os/main.go`)
   - Dual-layer OS enforcement via symlink-safe atomic `/etc/hosts` sync (`0.0.0.0` + `::`) + macOS DNS cache flush (`dscacheutil` / `mDNSResponder`) AND PAC routing to local `403` block (zero TLS MITM on blocked sites; Name-Constrained YouTube-only Root CA remains untouched).
   - Dashboard toggles for **Social Media**, **OTT & Streaming**, **Distraction Sites**, and **Custom Blocked Domains** (locked during Commitment Lock).
   - Built-in restricted adult content blocking is permanently active internally by default and intentionally omitted from Dashboard UI and status APIs.
   - Cleanly removed from `/etc/hosts` on authorized `sudo devfocus-os uninstall`.
7. **Reliable Auto-Start Across macOS Restarts** (`internal/macos/system.go`, `cmd/devfocus-os/main.go`, `packaging/macos/scripts/postinstall`)
   - Boot-resilient PAC + `/etc/hosts` watchdog recovers automatically when macOS boots before Wi-Fi initializes.
   - Root `LaunchDaemon` (`RunAtLoad: true`, `KeepAlive: true`) and Aqua-session `LaunchAgent` (`LimitLoadToSessionType: Aqua`, `RunAtLoad: true`, `KeepAlive: true`) ensure both the daemon and Menu Bar timer auto-start on every reboot.

### Security Audit & Hardening (v2.0.0)
- Strict RFC-1123 domain validation (`ValidateDomain`) blocking IP addresses, numeric TLDs, newlines, quotes, JS payloads, and protected domains (`localhost`, `youtube.com`, `github.com`) from `/etc/hosts` and `/proxy.pac`.
- Symlink-attack defense (`os.Lstat`) + mutex serialization + atomic `CreateTemp`/`fsync`/`Rename` for `/etc/hosts` writes.
- CSRF (`X-DevFocus-Client: 1` + `Sec-Fetch-Site`), DNS-rebinding (`Host`), and exact-origin checks on all new endpoints (`/api/commitment-lock`, `/api/heartbeat`).
- Commitment Lock anti-bypass checks preventing pre-disabled custom topics/channels from being enabled while locked, and monotonic timestamp anchoring resisting clock rollback.
- Zero `innerHTML` in YouTube injected script (full Trusted Types compliance) and zero leakage of hidden internal blocklists in Dashboard HTML or JSON APIs.

---

## [1.5.0] — Tag `v1.5.0` (`main` @ `0613f99`)

### Security Hardening
- X.509 **Name-Constrained Root CA** (`PermittedDNSDomainsCritical: true` restricted strictly to `youtube.com`, `youtu.be`, `youtube-nocookie.com`) with automatic rotation of legacy unconstrained CAs.
- Strict YouTube-only proxy pinning (SNI + inner `Host` + port `443`), blocking SSRF and open-proxy abuse with `403`.
- Hardened Control API (`127.0.0.1:8788`) against DNS rebinding, wildcard localhost origins, and CSRF; read-only `GET /api/status` + `POST /api/heartbeat`; strict `CSP`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`.
- Persisted exponential-backoff password lockout (`60s -> 5m -> 15m`), 8-character minimum password, PBKDF2-HMAC-SHA256 (600k iterations), atomic config/state writes, `--password-stdin` in installer, and server-side anti-spoof playback hold.

---

## [1.4.2] — Initial Stable Release (`main`)

- Isolated `dfos-*` DOM namespace eliminating flickering conflicts with the paused Chrome extension.
- Synchronous 0ms embedded topic rules bootstrap, YouTube Service Worker neutralization, and YouTube-only Auto Proxy (PAC) ensuring non-YouTube internet never breaks.
- Native macOS Menu Bar app (`DevFocus OS.app`) + Universal `.pkg`/`.dmg` installers.

---

## How to Revert / Roll Back

Because `v1.5.0` is tagged on `main` and `v2.0.0` lives on its own branch (`feature/v2-intervals-lock-site-blocker`):

- **Switch back to stable `v1.5.0` immediately:**
  ```bash
  git checkout main
  # or exact tag:
  git checkout v1.5.0
  make pkg
  ```
- **Revert a specific commit on this branch without losing history:**
  ```bash
  git revert <commit-sha>
  ```
- **Delete the v2.0.0 feature branch if no longer needed:**
  ```bash
  git checkout main
  git branch -D feature/v2-intervals-lock-site-blocker
  ```
