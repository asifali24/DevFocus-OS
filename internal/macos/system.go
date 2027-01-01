package macos

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"devfocus-os/internal/cert"
)

const (
	LaunchDaemonLabel     = "com.asif.devfocus-os"
	LaunchDaemonPlist     = "/Library/LaunchDaemons/com.asif.devfocus-os.plist"
	LaunchAgentLabel      = "com.asif.devfocus-os.ui"
	LaunchAgentPlist      = "/Library/LaunchAgents/com.asif.devfocus-os.ui.plist"
	MenuBarAppPath        = "/Applications/DevFocus OS.app"
	InstalledBinary       = "/usr/local/bin/devfocus-os"
	DefaultDataDir        = "/var/db/devfocus-os"
	LogPath               = "/var/log/devfocus-os.log"
	SystemConfigPlistPath = "/Library/Preferences/SystemConfiguration/preferences.plist"
)

// FileSignature returns a lightweight (modTimeUnixNano, size, ok) fingerprint using a single stat syscall.
// Watching preferences.plist and /etc/hosts with FileSignature avoids spawning thousands of subprocesses/hour.
func FileSignature(path string) (int64, int64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, false
	}
	return info.ModTime().UnixNano(), info.Size(), true
}

// ListActiveNetworkServices returns enabled macOS network service names (e.g. "Wi-Fi", "USB 10/100/1000 LAN").
func ListActiveNetworkServices() ([]string, error) {
	out, err := exec.Command("/usr/sbin/networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, fmt.Errorf("networksetup -listallnetworkservices: %w", err)
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "An asterisk") || strings.HasPrefix(line, "*") {
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

// EnsureAutoProxy configures macOS Auto Proxy Configuration (PAC) so ONLY YouTube and blocked sites
// route through the local filter while all other internet traffic goes DIRECT.
func EnsureAutoProxy(pacURL string) error {
	return configureAutoProxy(pacURL, false)
}

// RefreshAutoProxy forces macOS configd to broadcast a ProxyConfigurationChanged event (off -> on)
// ONCE on daemon startup or site-blocklist change so already-open browsers (Chrome/Safari/Arc)
// immediately drop cached "PAC failed -> DIRECT" state and reload /proxy.pac without restarting!
func RefreshAutoProxy(pacURL string) error {
	return configureAutoProxy(pacURL, true)
}

func configureAutoProxy(pacURL string, forceRefresh bool) error {
	services, err := ListActiveNetworkServices()
	if err != nil {
		return err
	}
	for _, svc := range services {
		// Clean up any legacy global HTTP/HTTPS proxy pointing to our localhost port
		disableLegacyLocalProxy(svc)

		if forceRefresh || !isAutoProxyConfigured(svc, pacURL) {
			if forceRefresh {
				_ = exec.Command("/usr/sbin/networksetup", "-setautoproxystate", svc, "off").Run()
			}
			_ = exec.Command("/usr/sbin/networksetup", "-setautoproxyurl", svc, pacURL).Run()
			_ = exec.Command("/usr/sbin/networksetup", "-setautoproxystate", svc, "on").Run()
		}
	}
	return nil
}

// DisableSystemProxy cleanly turns off Auto Proxy (PAC) as well as HTTP/HTTPS proxies on all services.
func DisableSystemProxy() error {
	services, err := ListActiveNetworkServices()
	if err != nil {
		return err
	}
	for _, svc := range services {
		_ = exec.Command("/usr/sbin/networksetup", "-setautoproxystate", svc, "off").Run()
		_ = exec.Command("/usr/sbin/networksetup", "-setwebproxystate", svc, "off").Run()
		_ = exec.Command("/usr/sbin/networksetup", "-setsecurewebproxystate", svc, "off").Run()
	}
	return nil
}

func isAutoProxyConfigured(service, wantURL string) bool {
	out, err := exec.Command("/usr/sbin/networksetup", "-getautoproxyurl", service).Output()
	if err != nil {
		return false
	}
	var enabled, url string
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Enabled":
			enabled = v
		case "URL":
			url = v
		}
	}
	return strings.EqualFold(enabled, "Yes") && url == wantURL
}

func disableLegacyLocalProxy(service string) {
	for _, pair := range [][2]string{
		{"-getwebproxy", "-setwebproxystate"},
		{"-getsecurewebproxy", "-setsecurewebproxystate"},
	} {
		out, err := exec.Command("/usr/sbin/networksetup", pair[0], service).Output()
		if err != nil {
			continue
		}
		text := string(out)
		if strings.Contains(text, "Enabled: Yes") && strings.Contains(text, "Server: 127.0.0.1") && strings.Contains(text, "Port: 8787") {
			_ = exec.Command("/usr/sbin/networksetup", pair[1], service, "off").Run()
		}
	}
}

// TrustRootCA adds ca.crt to the macOS System Keychain as a trusted root.
func TrustRootCA(certPath string) error {
	cmd := exec.Command("/usr/bin/security", "add-trusted-cert", "-d", "-r", "trustRoot",
		"-k", "/Library/Keychains/System.keychain", certPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("trust CA failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// UntrustRootCA removes the DevFocus OS Root CA from the macOS System Keychain.
func UntrustRootCA(certPath string) {
	if certPath != "" {
		_ = exec.Command("/usr/bin/security", "remove-trusted-cert", "-d", certPath).Run()
	}
	_ = exec.Command("/usr/bin/security", "delete-certificate", "-c", cert.CAName, "/Library/Keychains/System.keychain").Run()
}

// InstallLaunchDaemon safely replaces any existing LaunchDaemon without bootout/bootstrap races,
// starts the new daemon, and verifies it is actually listening.
func InstallLaunchDaemon(binaryPath, dataDir, proxyAddr, controlAddr string) error {
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>AssociatedBundleIdentifiers</key>
  <string>com.asif.devfocus-os.ui</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>--data-dir</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>2</integer>
  <key>WorkingDirectory</key>
  <string>/var/db/devfocus-os</string>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, LaunchDaemonLabel, binaryPath, dataDir, LogPath, LogPath)

	// 1. Cleanly bootout previous daemon and WAIT until launchd finishes tearing it down
	_ = exec.Command("/bin/launchctl", "bootout", "system/"+LaunchDaemonLabel).Run()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if err := exec.Command("/bin/launchctl", "print", "system/"+LaunchDaemonLabel).Run(); err != nil {
			break // Service is fully unloaded
		}
		time.Sleep(250 * time.Millisecond)
	}
	// Small settle buffer so sockets close cleanly
	time.Sleep(300 * time.Millisecond)

	// 2. Write plist atomically via CreateTemp owned by root:wheel
	if err := writeRootFileAtomic(LaunchDaemonPlist, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("write LaunchDaemon plist: %w", err)
	}

	// 3. Explicitly enable & bootstrap with retry (handles transient launchd EIO during rapid upgrades)
	_ = exec.Command("/bin/launchctl", "enable", "system/"+LaunchDaemonLabel).Run()
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		out, err := exec.Command("/bin/launchctl", "bootstrap", "system", LaunchDaemonPlist).CombinedOutput()
		if err == nil {
			lastErr = nil
			break
		}
		lastErr = fmt.Errorf("bootstrap attempt %d: %v (%s)", attempt+1, err, strings.TrimSpace(string(out)))
		// If already loaded, kickstart it cleanly
		if err2 := exec.Command("/bin/launchctl", "kickstart", "-kp", "system/"+LaunchDaemonLabel).Run(); err2 == nil {
			lastErr = nil
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}

	_ = exec.Command("/bin/launchctl", "kickstart", "-k", "system/"+LaunchDaemonLabel).Run()

	// 4. Verify BOTH proxy port and control /proxy.pac are actually accepting requests before enabling system proxy!
	if err := WaitForDaemonHealthy(proxyAddr, controlAddr, 8*time.Second); err != nil {
		return fmt.Errorf("daemon started but failed health check: %w", err)
	}
	return nil
}

// WaitForDaemonHealthy probes both the TCP proxy port and HTTP /proxy.pac endpoint.
func WaitForDaemonHealthy(proxyAddr, controlAddr string, timeout time.Duration) error {
	client := &http.Client{
		Timeout:   1 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	pacURL := "http://" + controlAddr + "/proxy.pac"
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		conn, err1 := net.DialTimeout("tcp", proxyAddr, 500*time.Millisecond)
		if err1 == nil {
			_ = conn.Close()
			resp, err2 := client.Get(pacURL)
			if err2 == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s and %s", proxyAddr, pacURL)
}

// UninstallLaunchDaemon stops and removes the root LaunchDaemon.
func UninstallLaunchDaemon() {
	_ = exec.Command("/bin/launchctl", "bootout", "system/"+LaunchDaemonLabel).Run()
	_ = exec.Command("/bin/launchctl", "unload", "-w", LaunchDaemonPlist).Run()
	_ = os.Remove(LaunchDaemonPlist)
}

// UninstallMenuBarAgent stops and removes the Menu Bar GUI LaunchAgent and .app bundle.
func UninstallMenuBarAgent() {
	if out, err := exec.Command("/usr/bin/stat", "-f", "%Su", "/dev/console").Output(); err == nil {
		user := strings.TrimSpace(string(out))
		if user != "" && user != "root" && user != "loginwindow" {
			if uidOut, err := exec.Command("/usr/bin/id", "-u", user).Output(); err == nil {
				uid := strings.TrimSpace(string(uidOut))
				if uid != "" {
					_ = exec.Command("/bin/launchctl", "bootout", "gui/"+uid+"/"+LaunchAgentLabel).Run()
				}
			}
		}
	}
	_ = os.Remove(LaunchAgentPlist)
	_ = exec.Command("/usr/bin/pkill", "-x", "DevFocusOSMenuBar").Run()
	_ = os.RemoveAll(MenuBarAppPath)
}

// ReadPasswordHidden prompts for a password with terminal echo turned off.
func ReadPasswordHidden(prompt string) (string, error) {
	fmt.Print(prompt)
	sttyOff := exec.Command("/bin/stty", "-echo")
	sttyOff.Stdin = os.Stdin
	echoDisabled := sttyOff.Run() == nil
	if echoDisabled {
		defer func() {
			sttyOn := exec.Command("/bin/stty", "echo")
			sttyOn.Stdin = os.Stdin
			_ = sttyOn.Run()
			fmt.Println()
		}()
	}
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// CopyBinary installs src binary to dst atomically with root:wheel 0755 permissions.
func CopyBinary(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read binary: %w", err)
	}
	if err := os.MkdirAll("/usr/local/bin", 0o755); err != nil {
		return err
	}
	if err := writeRootFileAtomic(dst, data, 0o755); err != nil {
		return fmt.Errorf("install binary: %w", err)
	}
	return nil
}

func writeRootFileAtomic(dst string, data []byte, perm os.FileMode) error {
	dir := "/usr/local/bin"
	if idx := strings.LastIndex(dst, "/"); idx > 0 {
		dir = dst[:idx]
	}
	f, err := os.CreateTemp(dir, ".devfocus-tmp-*")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	_ = f.Chown(0, 0)
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	return os.Rename(tmpName, dst)
}
