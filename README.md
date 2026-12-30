# DevFocus OS (macOS System-Wide YouTube Focus Daemon & Menu Bar App)

An OS-level, tamper-resistant macOS daemon + native Menu Bar GUI inspired by `youtube-dev-focus` — built in pure Go + Swift (zero external dependencies) so you **cannot disable it in browser extensions**, works across **all browsers & Incognito** (Chrome, Safari, Arc, Brave, Edge), enforces a **max 2-hour/day allowance** for non-programming YouTube topics, and requires a **Master Password** to unlock extra time, change rules, or uninstall.

---

## Features

- **System-Wide & Tamper-Resistant on macOS**:
  - Runs as a root `LaunchDaemon` (`/Library/LaunchDaemons/com.asif.devfocus-os.plist`, `KeepAlive: true`) with state stored in root-only `/var/db/devfocus-os` (`0700 root:wheel`).
  - Uses a **YouTube-only macOS Auto Proxy (PAC)** (`http://127.0.0.1:8788/proxy.pac`) so **only YouTube** routes through the local filter while **all other internet traffic goes `DIRECT`** (zero latency or breakage on banking, email, GitHub, Slack, etc.).
- **Native macOS Menu Bar Live Timer & GUI (`DevFocus OS.app`)**:
  - Displays your live remaining 2-hour non-dev pool right in the **top macOS Menu Bar next to the Battery icon** (auto-launched via `/Library/LaunchAgents/com.asif.devfocus-os.ui.plist`).
  - Click the Menu Bar timer anytime to toggle **Free Mode**, **Unlock Extra Time** with your Master Password, **Create/Change Master Password**, or open the native **Settings & Topic Rules** window.
- **Full `youtube-dev-focus` Filtering & Ad Blocking**:
  - All **15 built-in Programming & CS Topic Packs** (Java/JVM, Spring Boot, DSA, Networking, HLD, LLD, Databases, OS/Linux, Web Dev, Languages, Cloud/DevOps, AI/ML, Git/SWE, Cybersecurity, Mobile Dev).
  - **Custom Topics** & **Trusted Channels Whitelist** (with Quick-Add chips, Master Password required to save).
  - **Smart False-Positive Protection**: handles `C++20`, `C#`, `.NET`, `HTTP/3`, `Spring-Boot`, strips URLs from descriptions, and blocks noisy collisions (`Minecraft Java Edition`, `Taylor Swift`, `Rust Raid`, etc.).
  - **Dual-Layer Enforcement**: hides distracting cards/Shorts/ads on YouTube feeds using the isolated `dfos-*` DOM namespace **and** hard-blocks direct `/watch`, SPA `/youtubei/v1/player`, and `/shorts/*` playback of non-dev videos at the proxy layer.
  - **YouTube Ad Blocker**: blocks YouTube ad endpoints (`/pagead/`, `/api/stats/ads`, `/ptracking`, `/get_midroll_info`), strips `adPlacements`/`playerAds`/`adSlots`, hides cosmetic ad cards, and auto-skips video ads.
- **Smart 2-Hour Daily Non-Dev Allowance + Master Password Lock**:
  - **DevFocus Mode (Default)**: unlimited CS/programming videos.
  - **Free / Other Mode (Max 2h/day)**: only counts down while actively watching a non-CS video or Short — automatically pauses on CS videos, YouTube Home browsing, paused playback, or idle tabs, with midnight reset and clock-rollback tamper defense.
  - **Master Password Required** (PBKDF2-HMAC-SHA256, 600,000 iterations, brute-force rate-limited) to unlock extra time after 2h, edit topics/settings, or uninstall.

---

## Build & Package macOS Installer (`.pkg` & `.dmg`)

Requires macOS with Go 1.24+ and Xcode Command Line Tools (`swiftc`, `pkgbuild`, `productbuild`, `hdiutil`).

```bash
make test    # Run Go unit & race-detector tests
make pkg     # Builds Universal binary + DevFocus OS.app + dist/DevFocus-OS-*.pkg & .dmg
```

Double-click `dist/DevFocus-OS-*.pkg` to install (Right-Click → Open if macOS warns about an unsigned local package), create your Master Password, and restart open browsers once so they load the locally trusted YouTube-only Root CA.

---

## Daily CLI & Dashboard

- **Dashboard**: `http://127.0.0.1:8788` (or `https://www.youtube.com/__devfocus__/`)
- **CLI**:
  ```bash
  devfocus-os status                 # View mode, remaining 2h pool & stats
  devfocus-os free start             # Start using today's 2h non-dev allowance
  devfocus-os free stop              # Return to strict DevFocus & save remaining time
  devfocus-os unlock --minutes 30    # Unlock extra time (Master Password required)
  devfocus-os passwd                 # Change Master Password
  sudo devfocus-os uninstall         # Clean uninstall (Master Password required)
  ```
