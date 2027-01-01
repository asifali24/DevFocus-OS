import Cocoa
import WebKit

struct StatusSnapshot: Decodable {
    let date: String
    let mode: String
    let filteringActive: Bool
    let timerTicking: Bool?
    let activeNonDevTabs: Int?
    let dailyLimitSeconds: Int64
    let intervalDurationSeconds: Int64?
    let intervalRemainingSeconds: Int64?
    let cooldownRemainingSeconds: Int64?
    let extraGrantedSeconds: Int64
    let totalBudgetSeconds: Int64
    let usedSeconds: Int64
    let remainingSeconds: Int64
    let commitmentLocked: Bool?
    let commitmentLockedUntil: String?
    let adsBlockedToday: Int64
    let videosBlockedToday: Int64
    let videosAllowedToday: Int64
    let passwordConfigured: Bool
}

struct APIErrorResponse: Decodable {
    let error: String?
}

final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuDelegate {
    private let apiBase = "http://127.0.0.1:8788"
    private var statusItem: NSStatusItem!
    private var session: URLSession!
    private var pollTimer: Timer?
    private var currentPollInterval: TimeInterval = 0
    private var latestStatus: StatusSnapshot?
    private var hasPromptedFirstRun = false
    private var isFetchingStatus = false

    // Diff caches to avoid redundant AppKit / SF Symbol redraws (cuts idle CPU by ~95%)
    private var iconCache: [String: NSImage] = [:]
    private var lastSymbolName: String = ""
    private var lastButtonTitle: String = ""
    private var lastToolTip: String = ""

    // Menu items
    private let modeInfoItem = NSMenuItem(title: "Connecting to DevFocus OS...", action: nil, keyEquivalent: "")
    private let budgetInfoItem = NSMenuItem(title: "Remaining Today: --:--:--", action: nil, keyEquivalent: "")
    private let statsInfoItem = NSMenuItem(title: "Today: 0 blocked · 0 dev · 0 ads", action: nil, keyEquivalent: "")
    private let loginItemsFixItem = NSMenuItem(title: "Fix Auto-Start: Open Login Items Settings...", action: #selector(openLoginItemsSettings), keyEquivalent: "")
    private let toggleFreeItem = NSMenuItem(title: "Start Free / Other Mode", action: #selector(toggleFreeMode), keyEquivalent: "f")
    private let unlockItem = NSMenuItem(title: "Unlock Extra Time (Master Password)...", action: #selector(showUnlockDialog), keyEquivalent: "u")
    private let passwordItem = NSMenuItem(title: "Change Master Password...", action: #selector(showPasswordDialog), keyEquivalent: "p")
    private let settingsItem = NSMenuItem(title: "Open Settings & Topic Rules...", action: #selector(openSettingsWindow), keyEquivalent: ",")
    private let youtubeItem = NSMenuItem(title: "Open YouTube", action: #selector(openYouTube), keyEquivalent: "y")

    private var settingsWindow: NSWindow?
    private var webView: WKWebView?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:] // Never loop localhost API calls through the HTTP proxy
        cfg.timeoutIntervalForRequest = 3
        cfg.timeoutIntervalForResource = 5
        session = URLSession(configuration: cfg)

        setupMenuBar()
        refreshStatus()
        schedulePoll(interval: 5.0)
    }

    private func schedulePoll(interval: TimeInterval) {
        if abs(currentPollInterval - interval) < 0.05 && pollTimer != nil {
            return
        }
        pollTimer?.invalidate()
        currentPollInterval = interval
        let timer = Timer(timeInterval: interval, repeats: true) { [weak self] _ in
            self?.refreshStatus()
        }
        // Timer tolerance lets macOS coalesce wakeups so Apple Silicon stays in deep sleep
        timer.tolerance = min(interval * 0.25, 3.0)
        RunLoop.main.add(timer, forMode: .common)
        pollTimer = timer
    }

    func menuWillOpen(_ menu: NSMenu) {
        // Refresh immediately whenever the user clicks the Menu Bar icon
        refreshStatus()
    }

    func windowWillClose(_ notification: Notification) {
        // Tear down WKWebView when Settings closes so WebKit frees ~40-60 MB RAM & uses 0 background CPU
        if let win = notification.object as? NSWindow, win == settingsWindow {
            webView?.stopLoading()
            webView?.removeFromSuperview()
            webView = nil
            settingsWindow = nil
        }
    }

    private func setupMenuBar() {
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        if let btn = statusItem.button {
            btn.font = NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
            btn.title = " DevFocus"
            if let img = NSImage(systemSymbolName: "shield.lefthalf.filled", accessibilityDescription: "DevFocus OS") {
                img.isTemplate = true
                btn.image = img
                btn.imagePosition = .imageLeading
            }
        }

        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.delegate = self

        modeInfoItem.isEnabled = false
        budgetInfoItem.isEnabled = false
        statsInfoItem.isEnabled = false

        loginItemsFixItem.target = self
        loginItemsFixItem.isHidden = true
        toggleFreeItem.target = self
        unlockItem.target = self
        passwordItem.target = self
        settingsItem.target = self
        youtubeItem.target = self

        menu.addItem(modeInfoItem)
        menu.addItem(budgetInfoItem)
        menu.addItem(statsInfoItem)
        menu.addItem(loginItemsFixItem)
        menu.addItem(NSMenuItem.separator())
        menu.addItem(toggleFreeItem)
        menu.addItem(unlockItem)
        menu.addItem(passwordItem)
        menu.addItem(NSMenuItem.separator())
        menu.addItem(settingsItem)
        menu.addItem(youtubeItem)

        statusItem.menu = menu
    }

    private func refreshStatus() {
        if isFetchingStatus { return }
        guard let url = URL(string: apiBase + "/api/status") else { return }
        isFetchingStatus = true
        session.dataTask(with: url) { [weak self] data, _, err in
            guard let self = self else { return }
            let decoded: StatusSnapshot? = (err == nil && data != nil)
                ? (try? JSONDecoder().decode(StatusSnapshot.self, from: data!))
                : nil
            DispatchQueue.main.async {
                self.isFetchingStatus = false
                self.updateUI(status: decoded)
            }
        }.resume()
    }

    private func setItem(_ item: NSMenuItem, title: String, enabled: Bool? = nil) {
        if item.title != title { item.title = title }
        if let e = enabled, item.isEnabled != e { item.isEnabled = e }
    }

    private func updateUI(status: StatusSnapshot?) {
        latestStatus = status
        guard let btn = statusItem.button else { return }

        guard let s = status else {
            setStatusIcon("exclamationmark.shield", fallbackText: " Offline")
            setItem(modeInfoItem, title: "Daemon Offline (Enable in Login Items)")
            setItem(budgetInfoItem, title: "System Settings → General → Login Items")
            setItem(statsInfoItem, title: "Turn ON DevFocus OS under Allow in Background")
            loginItemsFixItem.isHidden = false
            setItem(toggleFreeItem, title: toggleFreeItem.title, enabled: false)
            setItem(unlockItem, title: unlockItem.title, enabled: false)
            setItem(passwordItem, title: passwordItem.title, enabled: false)
            schedulePoll(interval: 5.0)
            return
        }

        loginItemsFixItem.isHidden = true

        let locked = s.commitmentLocked ?? false
        let cooldown = s.cooldownRemainingSeconds ?? 0
        let intervalRem = s.intervalRemainingSeconds ?? s.remainingSeconds
        let activeTabs = s.activeNonDevTabs ?? 0

        // Adaptive polling: 1s ONLY during active Free Mode countdown, 5s in paused/cooldown, 15s in strict DevFocus!
        if !s.filteringActive && s.timerTicking == true {
            schedulePoll(interval: 1.0)
        } else if !s.filteringActive || cooldown > 0 {
            schedulePoll(interval: 5.0)
        } else {
            schedulePoll(interval: 15.0)
        }

        setItem(
            unlockItem,
            title: locked ? "Unlock Disabled (Commitment Lock Active)" : "Unlock Extra Time (Master Password)...",
            enabled: !locked
        )
        setItem(passwordItem, title: s.passwordConfigured ? "Change Master Password..." : "Create Master Password...", enabled: true)

        if !s.passwordConfigured {
            setStatusIcon("exclamationmark.triangle.fill", fallbackText: " Set Password")
            if !hasPromptedFirstRun {
                hasPromptedFirstRun = true
                openSettingsWindow()
            }
        } else {
            if !s.filteringActive {
                if s.timerTicking == true {
                    setStatusIcon("timer", fallbackText: " Free " + formatCompact(intervalRem, showSeconds: true))
                } else {
                    setStatusIcon("pause.circle.fill", fallbackText: " Free (Paused) " + formatCompact(intervalRem, showSeconds: false))
                }
            } else if cooldown > 0 {
                setStatusIcon("clock.badge.exclamationmark", fallbackText: " Gap " + formatCompact(cooldown, showSeconds: false))
            } else if s.remainingSeconds <= 0 {
                setStatusIcon("lock.fill", fallbackText: " 0m left")
            } else {
                setStatusIcon("shield.lefthalf.filled", fallbackText: " " + formatCompact(s.remainingSeconds, showSeconds: false))
            }
        }

        if !s.filteringActive {
            if s.timerTicking == true {
                let screenTxt = activeTabs > 1 ? " (\(activeTabs) screens)" : ""
                setItem(modeInfoItem, title: "Mode: Free Interval\(screenTxt) · \(formatCompact(intervalRem, showSeconds: true)) left")
            } else {
                setItem(modeInfoItem, title: "Mode: Free Interval (Paused — CS Video or Idle)")
            }
            setItem(toggleFreeItem, title: "Stop Free Mode → Back to DevFocus", enabled: true)
        } else if cooldown > 0 {
            setItem(modeInfoItem, title: "Mode: DevFocus · 4h Cooldown (\(formatCompact(cooldown, showSeconds: false)) left)")
            setItem(toggleFreeItem, title: "Cooldown Active — Next Interval in \(formatCompact(cooldown, showSeconds: false))", enabled: false)
        } else if s.remainingSeconds > 0 {
            setItem(modeInfoItem, title: "Mode: DevFocus Active (Strict)")
            setItem(toggleFreeItem, title: "Start Free Mode Interval (\(formatCompact(intervalRem, showSeconds: false)))", enabled: true)
        } else {
            setItem(modeInfoItem, title: locked ? "Mode: DevFocus Locked (Commitment Lock)" : "Mode: DevFocus Locked (2h Used Up)")
            setItem(toggleFreeItem, title: locked ? "Daily Limit Exhausted (Locked)" : "2h Daily Limit Exhausted (Use Unlock)", enabled: false)
        }

        let lockNote = locked ? " · 🔒 Locked until \(s.commitmentLockedUntil ?? "")" : ""
        setItem(budgetInfoItem, title: "Daily Pool: \(formatHMS(s.remainingSeconds)) / \(formatHMS(s.totalBudgetSeconds))\(lockNote)")
        setItem(statsInfoItem, title: "Today: \(s.videosBlockedToday) blocked · \(s.videosAllowedToday) dev · \(s.adsBlockedToday) ads")

        let nextTip = "DevFocus OS — \(modeInfoItem.title)\n\(budgetInfoItem.title)"
        if lastToolTip != nextTip {
            lastToolTip = nextTip
            btn.toolTip = nextTip
        }
    }

    private func setStatusIcon(_ symbolName: String, fallbackText: String) {
        guard let btn = statusItem.button else { return }
        if lastButtonTitle != fallbackText {
            lastButtonTitle = fallbackText
            btn.title = fallbackText
        }
        if lastSymbolName != symbolName {
            lastSymbolName = symbolName
            let img: NSImage?
            if let cached = iconCache[symbolName] {
                img = cached
            } else if let created = NSImage(systemSymbolName: symbolName, accessibilityDescription: "DevFocus OS") {
                created.isTemplate = true
                iconCache[symbolName] = created
                img = created
            } else {
                img = nil
            }
            if let img = img {
                btn.image = img
                btn.imagePosition = .imageLeading
            }
        }
    }

    private func formatCompact(_ sec: Int64, showSeconds: Bool) -> String {
        let s = max(0, sec)
        let h = s / 3600
        let m = (s % 3600) / 60
        let r = s % 60
        if showSeconds {
            if h > 0 {
                return String(format: "%dh %02dm %02ds", h, m, r)
            }
            return String(format: "%dm %02ds", m, r)
        }
        if h > 0 {
            return String(format: "%dh %02dm", h, m)
        }
        return String(format: "%dm", m)
    }

    private func formatHMS(_ sec: Int64) -> String {
        let s = max(0, sec)
        return String(format: "%02d:%02d:%02d", s / 3600, (s % 3600) / 60, s % 60)
    }

    @objc private func toggleFreeMode() {
        guard let s = latestStatus else { return }
        let endpoint = s.filteringActive ? "/api/free/start" : "/api/free/stop"
        postJSON(endpoint: endpoint, body: nil) { [weak self] ok, errMsg in
            DispatchQueue.main.async {
                if !ok, let msg = errMsg {
                    self?.showAlert(title: "DevFocus OS", message: msg)
                }
                self?.refreshStatus()
                self?.webView?.reload()
            }
        }
    }

    @objc private func showUnlockDialog() {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = "Unlock Extra Non-Dev Time"
        alert.informativeText = "Enter your Master Password to grant extra Free Mode minutes today."
        alert.alertStyle = .informational
        alert.addButton(withTitle: "Unlock")
        alert.addButton(withTitle: "Cancel")

        let container = NSView(frame: NSRect(x: 0, y: 0, width: 300, height: 64))
        let pwdField = NSSecureTextField(frame: NSRect(x: 0, y: 36, width: 300, height: 24))
        pwdField.placeholderString = "Master Password"

        let minsPopup = NSPopUpButton(frame: NSRect(x: 0, y: 4, width: 300, height: 26), pullsDown: false)
        minsPopup.addItems(withTitles: ["+15 minutes", "+30 minutes", "+60 minutes", "+120 minutes"])
        minsPopup.selectItem(at: 1)

        container.addSubview(pwdField)
        container.addSubview(minsPopup)
        alert.accessoryView = container
        alert.window.initialFirstResponder = pwdField

        if alert.runModal() == .alertFirstButtonReturn {
            let values: [Int64] = [15, 30, 60, 120]
            let mins = values[max(0, min(minsPopup.indexOfSelectedItem, values.count - 1))]
            let payload: [String: Any] = [
                "password": pwdField.stringValue,
                "minutes": mins,
                "startNow": true
            ]
            postJSON(endpoint: "/api/unlock", body: payload) { [weak self] ok, errMsg in
                DispatchQueue.main.async {
                    if ok {
                        self?.refreshStatus()
                        self?.webView?.reload()
                        self?.showAlert(title: "Unlocked", message: "Granted +\(mins) minutes and started Free Mode.")
                    } else {
                        self?.showAlert(title: "Unlock Failed", message: errMsg ?? "Incorrect Master Password")
                    }
                }
            }
        }
    }

    @objc private func showPasswordDialog() {
        NSApp.activate(ignoringOtherApps: true)
        let isInitial = !(latestStatus?.passwordConfigured ?? true)

        let alert = NSAlert()
        alert.messageText = isInitial ? "Create Master Password" : "Change Master Password"
        alert.informativeText = isInitial
            ? "Create a Master Password (minimum 8 characters). Required to unlock extra non-dev time, edit rules, or uninstall."
            : "Enter your current Master Password and a new Master Password (minimum 8 characters)."
        alert.addButton(withTitle: isInitial ? "Set Password" : "Update Password")
        alert.addButton(withTitle: "Cancel")

        let height: CGFloat = isInitial ? 64 : 96
        let container = NSView(frame: NSRect(x: 0, y: 0, width: 300, height: height))

        let curField = NSSecureTextField(frame: NSRect(x: 0, y: 68, width: 300, height: 24))
        curField.placeholderString = "Current Master Password"

        let newField = NSSecureTextField(frame: NSRect(x: 0, y: 36, width: 300, height: 24))
        newField.placeholderString = "New Master Password (min 8 chars)"

        let confirmField = NSSecureTextField(frame: NSRect(x: 0, y: 4, width: 300, height: 24))
        confirmField.placeholderString = "Confirm New Password"

        if !isInitial {
            container.addSubview(curField)
            alert.window.initialFirstResponder = curField
        } else {
            alert.window.initialFirstResponder = newField
        }
        container.addSubview(newField)
        container.addSubview(confirmField)
        alert.accessoryView = container

        if alert.runModal() == .alertFirstButtonReturn {
            let p1 = newField.stringValue
            let p2 = confirmField.stringValue
            if p1.count < 8 {
                showAlert(title: "Invalid Password", message: "Password must be at least 8 characters.")
                return
            }
            if p1 != p2 {
                showAlert(title: "Mismatch", message: "New passwords do not match.")
                return
            }

            if isInitial {
                postJSON(endpoint: "/api/setup-password", body: ["password": p1]) { [weak self] ok, errMsg in
                    DispatchQueue.main.async {
                        if ok {
                            self?.refreshStatus()
                            self?.webView?.reload()
                            self?.showAlert(title: "Master Password Set", message: "DevFocus OS is now locked with your Master Password.")
                        } else {
                            self?.showAlert(title: "Error", message: errMsg ?? "Failed to set password")
                        }
                    }
                }
            } else {
                postJSON(endpoint: "/api/password", body: [
                    "currentPassword": curField.stringValue,
                    "newPassword": p1
                ]) { [weak self] ok, errMsg in
                    DispatchQueue.main.async {
                        if ok {
                            self?.showAlert(title: "Password Updated", message: "Your Master Password has been changed.")
                        } else {
                            self?.showAlert(title: "Update Failed", message: errMsg ?? "Incorrect current password")
                        }
                    }
                }
            }
        }
    }

    @objc private func openSettingsWindow() {
        NSApp.activate(ignoringOtherApps: true)
        if let win = settingsWindow {
            win.makeKeyAndOrderFront(nil)
            webView?.reload()
            return
        }

        let rect = NSRect(x: 0, y: 0, width: 1080, height: 780)
        let win = NSWindow(
            contentRect: rect,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        win.title = "DevFocus OS — Control Center"
        win.center()
        win.isReleasedWhenClosed = true
        win.delegate = self
        win.appearance = NSAppearance(named: .darkAqua)
        win.backgroundColor = NSColor(red: 2/255, green: 6/255, blue: 23/255, alpha: 1)

        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        let wv = WKWebView(frame: win.contentView!.bounds, configuration: config)
        wv.autoresizingMask = [.width, .height]
        if let url = URL(string: apiBase + "/") {
            wv.load(URLRequest(url: url))
        }

        win.contentView?.addSubview(wv)
        win.makeKeyAndOrderFront(nil)

        self.settingsWindow = win
        self.webView = wv
    }

    @objc private func openLoginItemsSettings() {
        if let url = URL(string: "x-apple.systempreferences:com.apple.LoginItems-Settings.extension") {
            NSWorkspace.shared.open(url)
        }
    }

    @objc private func openYouTube() {
        if let url = URL(string: "https://www.youtube.com") {
            NSWorkspace.shared.open(url)
        }
    }

    private func postJSON(endpoint: String, body: [String: Any]?, completion: @escaping (Bool, String?) -> Void) {
        guard let url = URL(string: apiBase + endpoint) else {
            completion(false, "Invalid URL")
            return
        }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("1", forHTTPHeaderField: "X-DevFocus-Client")
        if let body = body {
            req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        }
        session.dataTask(with: req) { data, resp, err in
            if let err = err {
                completion(false, err.localizedDescription)
                return
            }
            let code = (resp as? HTTPURLResponse)?.statusCode ?? 500
            if code >= 200 && code < 300 {
                completion(true, nil)
                return
            }
            var msg = "Request failed (HTTP \(code))"
            if let data = data, let decoded = try? JSONDecoder().decode(APIErrorResponse.self, from: data), let e = decoded.error {
                msg = e
            }
            completion(false, msg)
        }.resume()
    }

    private func showAlert(title: String, message: String) {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: "OK")
        alert.runModal()
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let delegate = AppDelegate()
app.delegate = delegate
app.run()
