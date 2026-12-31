# DevFocus OS (macOS System-Wide YouTube Focus Daemon, Site Blocker & Menu Bar App)

An OS-level, tamper-resistant macOS daemon + native Menu Bar GUI inspired by `youtube-dev-focus` — built in pure Go + Swift (zero external dependencies) so you **cannot disable it in browser extensions**, works across **all browsers & Incognito** (Chrome, Safari, Arc, Brave, Edge), enforces **interval-based Free Mode with a 4-hour minimum cooldown**, supports a **Dynamic 30-Day Commitment Lock**, blocks **Social Media, OTT & Distraction websites at the OS level**, and requires a **Master Password** to change rules or uninstall.

---

## Features (v2.0.0)

- **System-Wide & Auto-Starting on macOS Boot/Restart**:
  - Root `LaunchDaemon` (`/Library/LaunchDaemons/com.asif.devfocus-os.plist`, `RunAtLoad: true`, `KeepAlive: true`) with root-only state in `/var/db/devfocus-os` (`0700 root:wheel`).
  - Native macOS Menu Bar app (`DevFocus OS.app`) auto-starts on every login/reboot via Aqua `LaunchAgent` (`/Library/LaunchAgents/com.asif.devfocus-os.ui.plist`).
  - Uses a **YouTube + Blocked-Sites PAC** (`http://127.0.0.1:8788/proxy.pac`) + **Name-Constrained YouTube-only Root CA** so all normal internet traffic (GitHub, docs, banking, Slack) goes `DIRECT` with zero MITM.
- **Draggable & Hideable Floating Pill**:
  - Drag the on-page YouTube status pill anywhere on screen (position saved automatically), or click `×` to hide it into a tiny corner shield (`🛡`) button.
- **Interval-Based Free Mode + 4-Hour Cooldown**:
  - Max **2 hours/day** total non-CS allowance, consumed in bounded **30-minute intervals** (configurable) with a mandatory **4-hour minimum gap** between intervals so you cannot burn all 2 hours in one sitting.
  - **Instant Playback Stop**: the second an interval or daily limit ends, any playing non-CS video is immediately paused and covered with a cooldown overlay while CS/programming videos keep playing uninterrupted.
  - **Multi-Screen / Multi-Tab Tracking**: if YouTube is open across multiple monitors or tabs and *any* screen is playing a non-CS video, the timer counts down at 1x real time (and a CS video on screen 1 never pauses a non-CS video on screen 2).
- **Dynamic Commitment Lock (Default 30 Days)**:
  - Lock DevFocus OS for 1–365 days (default 30) from the Dashboard or CLI (`devfocus-os lock --days 30`).
  - Even **with your Master Password**, timer resets, extra-time unlocks, rule relaxations, unblocking websites, and `uninstall` are blocked until the lock expires (resistant to restarts and clock rollbacks).
- **OS-Level Website Blocker**:
  - Blocks **Social Media**, **OTT / Streaming**, **Distraction Sites**, and custom domains via atomic `/etc/hosts` sync + PAC `403` blocking (plus always-on internal restricted content blocking).
- **Full `youtube-dev-focus` Filtering & Ad Blocking**:
  - 15 built-in Programming & CS Topic Packs, Custom Topics, Trusted Channels Whitelist, Shorts blocking, false-positive noise filtering, and YouTube ad blocking.

---

## Build & Package macOS Installer (`.pkg` & `.dmg`)

Requires macOS with Go 1.24+ and Xcode Command Line Tools (`swiftc`, `pkgbuild`, `productbuild`, `hdiutil`).

```bash
make test    # Run Go unit & race-detector tests
make pkg     # Builds Universal binary + DevFocus OS.app + dist/DevFocus-OS-2.0.0.pkg & .dmg
```

Double-click `dist/DevFocus-OS-2.0.0.pkg` to install (Right-Click → Open if macOS warns about an unsigned local package), create your Master Password (min 8 characters), and restart open browsers once so they load the locally trusted YouTube-only Root CA.

---

## Daily CLI & Dashboard

- **Dashboard**: `http://127.0.0.1:8788` (or `https://www.youtube.com/__devfocus__/`)
- **CLI**:
  ```bash
  devfocus-os status                 # View mode, interval/4h cooldown, lock & daily pool
  devfocus-os free start             # Start a Free Mode interval (30m max, 4h min gap)
  devfocus-os free stop              # Return to strict DevFocus & preserve remaining time
  devfocus-os unlock --minutes 30    # Unlock extra time (disabled during Commitment Lock)
  devfocus-os lock --days 30         # Activate 30-day Commitment Lock (cannot reset/uninstall)
  devfocus-os passwd                 # Change Master Password
  sudo devfocus-os uninstall         # Clean uninstall (blocked during Commitment Lock)
  ```

See [CHANGELOG.md](CHANGELOG.md) for full release history and rollback instructions.
