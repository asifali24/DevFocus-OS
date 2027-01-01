package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"devfocus-os/internal/blocker"
	"devfocus-os/internal/cert"
	"devfocus-os/internal/macos"
	"devfocus-os/internal/proxy"
	"devfocus-os/internal/state"
	"devfocus-os/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "daemon":
		runDaemon(os.Args[2:])
	case "install":
		runInstall(os.Args[2:])
	case "uninstall":
		runUninstall(os.Args[2:])
	case "status":
		runStatus(os.Args[2:])
	case "free":
		runFree(os.Args[2:])
	case "unlock":
		runUnlock(os.Args[2:])
	case "lock":
		runLock(os.Args[2:])
	case "passwd":
		runPasswd(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`DevFocus OS — System-Wide YouTube Focus Daemon for macOS

Usage:
  sudo devfocus-os install              Install root LaunchDaemon, Root CA, Master Password & system proxy
  sudo devfocus-os uninstall            Verify Master Password, disable proxy, remove daemon & CA
  devfocus-os status                    Show live mode, interval/cooldown, lock & 2h daily budget
  devfocus-os free start                Start a Free Mode interval (default 30m max, 4h gap)
  devfocus-os free stop                 Stop Free Mode and return to strict DevFocus immediately
  devfocus-os unlock [--minutes 30]     Enter Master Password to unlock extra time (blocked during lock)
  devfocus-os lock [--days 30]          Activate Commitment Lock (cannot reset/unlock/uninstall until expiry)
  devfocus-os passwd                    Change Master Password
  devfocus-os daemon [--data-dir PATH] [--dev]
                                        Run proxy + control dashboard (used by LaunchDaemon or --dev testing)`)
}

func runDaemon(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	dataDir := fs.String("data-dir", macos.DefaultDataDir, "Directory storing config, state, and local Root CA")
	devMode := fs.Bool("dev", false, "Local dev/test mode (does NOT touch macOS system proxy)")
	proxyAddr := fs.String("proxy-addr", "", "Override proxy listen address (default 127.0.0.1:8787)")
	controlAddr := fs.String("control-addr", "", "Override control dashboard address (default 127.0.0.1:8788)")
	_ = fs.Parse(args)

	store, err := state.Open(*dataDir)
	if err != nil {
		log.Fatalf("Failed to open store in %s: %v", *dataDir, err)
	}

	ca, err := cert.LoadOrCreate(filepath.Join(*dataDir, "certs"))
	if err != nil {
		log.Fatalf("Failed to initialize local CA: %v", err)
	}

	cfg := store.Config()
	pAddr := cfg.ProxyAddr
	if *proxyAddr != "" {
		pAddr = *proxyAddr
	}
	cAddr := cfg.ControlAddr
	if *controlAddr != "" {
		cAddr = *controlAddr
	}

	controlHandler := web.New(store, pAddr, cAddr)
	pacURL := "http://" + cAddr + "/proxy.pac"
	if !*devMode && os.Geteuid() == 0 {
		syncHosts := func() {
			if err := blocker.SyncEtcHosts(store.Config().Sites); err != nil {
				log.Printf("Warning: /etc/hosts site-blocker sync failed: %v", err)
			}
			// Re-broadcast PAC when blocked sites change so open browsers pick up new domains immediately
			if store.Config().EnforceSystemProxy {
				_ = macos.RefreshAutoProxy(pacURL)
			}
		}
		controlHandler.SetOnConfigSaved(syncHosts)
		if err := blocker.SyncEtcHosts(store.Config().Sites); err != nil {
			log.Printf("Warning: initial /etc/hosts site-blocker sync failed: %v", err)
		}
	}
	proxyHandler := proxy.New(store, ca, controlHandler)

	controlSrv := &http.Server{
		Addr:              cAddr,
		Handler:           controlHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	proxySrv := &http.Server{
		Addr:              pAddr,
		Handler:           proxyHandler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Adaptive budget ticker: 1s while Free Mode is active, 15s idle sleep in strict DevFocus (near-zero CPU)
	go func() {
		timer := time.NewTimer(1 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				store.Tick()
				if store.NeedsFastTick() {
					timer.Reset(1 * time.Second)
				} else {
					timer.Reset(15 * time.Second)
				}
			}
		}
	}()

	// Zero-fork macOS Proxy (PAC) & /etc/hosts Watchdog:
	// Forces a one-time PAC refresh on startup so already-open browsers reload /proxy.pac immediately,
	// then uses lightweight stat() checks every 3s (0 subprocesses/hr when unchanged!).
	if !*devMode && cfg.EnforceSystemProxy {
		go func() {
			_ = macos.WaitForDaemonHealthy(pAddr, cAddr, 10*time.Second)
			lastProxyErr := ""
			var lastNetMtime, lastNetSize int64
			var lastHostsMtime, lastHostsSize int64
			lastFullCheck := time.Time{}

			applyPAC := func(forceRefresh bool) {
				var err error
				if forceRefresh {
					err = macos.RefreshAutoProxy(pacURL)
				} else {
					err = macos.EnsureAutoProxy(pacURL)
				}
				if err != nil {
					if err.Error() != lastProxyErr {
						log.Printf("PAC proxy watchdog waiting on network services: %v", err)
						lastProxyErr = err.Error()
					}
					return
				}
				if lastProxyErr != "" {
					log.Printf("PAC proxy watchdog recovered cleanly.")
					lastProxyErr = ""
				}
				lastNetMtime, lastNetSize, _ = macos.FileSignature(macos.SystemConfigPlistPath)
				lastFullCheck = time.Now()
			}

			applyHosts := func() {
				if os.Geteuid() != 0 {
					return
				}
				_ = blocker.SyncEtcHosts(store.Config().Sites)
				lastHostsMtime, lastHostsSize, _ = macos.FileSignature(blocker.EtcHostsPath)
			}

			// Force refresh ONCE on startup so any browser opened before daemon startup drops cached DIRECT state!
			applyPAC(true)
			applyHosts()

			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					nm, ns, netOK := macos.FileSignature(macos.SystemConfigPlistPath)
					if lastProxyErr != "" {
						applyPAC(true)
					} else if !netOK || nm != lastNetMtime || ns != lastNetSize || time.Since(lastFullCheck) >= 10*time.Minute {
						applyPAC(false)
					}
					if os.Geteuid() == 0 {
						hm, hs, hostsOK := macos.FileSignature(blocker.EtcHostsPath)
						if !hostsOK || hm != lastHostsMtime || hs != lastHostsSize {
							applyHosts()
						}
					}
				}
			}
		}()
	}

	go func() {
		log.Printf("DevFocus OS Control Dashboard listening on http://%s", cAddr)
		if err := controlSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Control server error: %v", err)
		}
	}()

	go func() {
		log.Printf("DevFocus OS YouTube Proxy listening on http://%s (dev=%v)", pAddr, *devMode)
		if err := proxySrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Proxy server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down DevFocus OS daemon...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = proxySrv.Shutdown(shutCtx)
	_ = controlSrv.Shutdown(shutCtx)
	store.Tick()
}

func runInstall(args []string) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	dataDir := fs.String("data-dir", macos.DefaultDataDir, "Root-owned data directory")
	limitMins := fs.Int64("daily-minutes", 120, "Daily non-dev YouTube allowance in minutes (default 120 = 2 hours)")
	nonInteractive := fs.Bool("non-interactive", false, "Non-interactive install (used by macOS .pkg installer)")
	passwordStdin := fs.Bool("password-stdin", false, "Read initial Master Password from stdin in non-interactive mode")
	_ = fs.Parse(args)

	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: install must be run as root: sudo ./devfocus-os install")
		os.Exit(1)
	}

	fmt.Println("=== DevFocus OS macOS System Installer ===")
	fmt.Println("This installs a root LaunchDaemon so YouTube filtering cannot be casually disabled,")
	fmt.Printf("allows max %d min/day of non-dev topics, and requires your Master Password to unlock or uninstall.\n\n", *limitMins)

	store, err := state.Open(*dataDir)
	if err != nil {
		log.Fatalf("Failed to initialize %s: %v", *dataDir, err)
	}
	_ = os.Chown(*dataDir, 0, 0)
	_ = os.Chmod(*dataDir, 0o700)

	if !store.Status().PasswordConfigured {
		if *nonInteractive {
			var initPwd string
			if *passwordStdin {
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				initPwd = strings.TrimRight(line, "\r\n")
			}
			if initPwd != "" {
				if err := store.SetInitialPassword(initPwd); err != nil {
					log.Fatalf("Failed to set initial password: %v", err)
				}
				if *limitMins != 120 {
					cfg := store.Config()
					if _, err := store.UpdateConfig(initPwd, state.ConfigUpdateParams{
						DailyLimitMinutes: *limitMins,
						IntervalMinutes:   cfg.IntervalDurationSeconds / 60,
						CooldownMinutes:   cfg.CooldownGapSeconds / 60,
						AutoPauseMinutes:  cfg.AutoPauseIdleSeconds / 60,
						Filter:            cfg.Filter,
						Sites:             &cfg.Sites,
					}); err != nil {
						log.Fatalf("Failed to set daily limit: %v", err)
					}
				}
				fmt.Println("✓ Master Password hashed (PBKDF2-HMAC-SHA256) and stored in root-only directory.")
			} else {
				fmt.Println("ℹ No initial password passed; user will set Master Password on first Dashboard open.")
			}
		} else {
			pwd1, err := macos.ReadPasswordHidden("Create Master Password (min 8 chars): ")
			if err != nil {
				log.Fatalf("Read password: %v", err)
			}
			pwd2, err := macos.ReadPasswordHidden("Confirm Master Password: ")
			if err != nil {
				log.Fatalf("Confirm password: %v", err)
			}
			if pwd1 != pwd2 {
				log.Fatal("Passwords do not match. Aborting install.")
			}
			if err := store.SetInitialPassword(pwd1); err != nil {
				log.Fatalf("Failed to set password: %v", err)
			}
			if *limitMins != 120 {
				cfg := store.Config()
				if _, err := store.UpdateConfig(pwd1, state.ConfigUpdateParams{
					DailyLimitMinutes: *limitMins,
					IntervalMinutes:   cfg.IntervalDurationSeconds / 60,
					CooldownMinutes:   cfg.CooldownGapSeconds / 60,
					AutoPauseMinutes:  cfg.AutoPauseIdleSeconds / 60,
					Filter:            cfg.Filter,
					Sites:             &cfg.Sites,
				}); err != nil {
					log.Fatalf("Failed to set daily limit: %v", err)
				}
			}
			fmt.Println("✓ Master Password hashed (PBKDF2-HMAC-SHA256) and stored in root-only directory.")
		}
	} else {
		fmt.Println("✓ Existing Master Password preserved.")
	}

	ca, err := cert.LoadOrCreate(filepath.Join(*dataDir, "certs"))
	if err != nil {
		log.Fatalf("Generate local CA: %v", err)
	}
	if ca.WasRegenerated() {
		// Remove any legacy unconstrained CA from System Keychain before trusting the Name-Constrained CA
		macos.UntrustRootCA("")
	}
	fmt.Println("✓ Name-Constrained YouTube-only Root CA ready:", ca.CertPath())

	if err := macos.TrustRootCA(ca.CertPath()); err != nil {
		log.Fatalf("Failed to trust CA in macOS System Keychain: %v", err)
	}
	fmt.Println("✓ Root CA trusted in macOS System Keychain (Chrome, Safari, Arc, Brave).")

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("Locate executable: %v", err)
	}
	resolvedExe, _ := filepath.EvalSymlinks(exePath)
	resolvedDst, _ := filepath.EvalSymlinks(macos.InstalledBinary)
	if resolvedExe == "" {
		resolvedExe = exePath
	}
	if resolvedExe != macos.InstalledBinary && resolvedExe != resolvedDst {
		if err := macos.CopyBinary(exePath, macos.InstalledBinary); err != nil {
			log.Fatalf("Install binary: %v", err)
		}
		fmt.Println("✓ Installed binary to", macos.InstalledBinary)
	} else {
		fmt.Println("✓ Binary already in place at", macos.InstalledBinary)
	}

	cfg := store.Config()
	if err := macos.InstallLaunchDaemon(macos.InstalledBinary, *dataDir, cfg.ProxyAddr, cfg.ControlAddr); err != nil {
		log.Fatalf("Install LaunchDaemon: %v", err)
	}
	fmt.Println("✓ Root LaunchDaemon installed, started, and verified healthy (KeepAlive=true).")

	pacURL := "http://" + cfg.ControlAddr + "/proxy.pac"
	if err := macos.EnsureAutoProxy(pacURL); err != nil {
		log.Printf("Warning: could not auto-configure macOS PAC proxy: %v", err)
	} else {
		fmt.Printf("✓ macOS YouTube-only Auto Proxy (PAC) active (%s) — all other sites go DIRECT!\n", pacURL)
	}

	fmt.Println("\n🎉 DevFocus OS is LIVE across all browsers & Incognito!")
	fmt.Printf("   Dashboard: http://%s  (or https://www.youtube.com/__devfocus__/)\n", cfg.ControlAddr)
	fmt.Println("   CLI:       devfocus-os status | free start | free stop | unlock")
	fmt.Println("   Note:      Restart open browsers once so they pick up the newly trusted System Keychain CA.")
}

func runUninstall(args []string) {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	dataDir := fs.String("data-dir", macos.DefaultDataDir, "Root-owned data directory")
	_ = fs.Parse(args)

	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: uninstall must be run as root: sudo devfocus-os uninstall")
		os.Exit(1)
	}

	store, err := state.Open(*dataDir)
	if err != nil {
		log.Fatalf("Open store: %v", err)
	}

	if store.Status().PasswordConfigured {
		pwd, err := macos.ReadPasswordHidden("Enter Master Password to uninstall DevFocus OS: ")
		if err != nil {
			log.Fatalf("Read password: %v", err)
		}
		if err := store.VerifyUninstallAllowed(pwd); err != nil {
			fmt.Fprintf(os.Stderr, "✗ Uninstall denied: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Println("✓ Master Password verified. Uninstalling DevFocus OS...")
	macos.UninstallMenuBarAgent()
	fmt.Println("✓ Stopped and removed Menu Bar GUI app and LaunchAgent.")
	macos.UninstallLaunchDaemon()
	fmt.Println("✓ Stopped and removed LaunchDaemon.")

	if err := macos.DisableSystemProxy(); err != nil {
		log.Printf("Warning disabling system proxy: %v", err)
	} else {
		fmt.Println("✓ Disabled macOS System Web/HTTPS Proxy.")
	}

	if err := blocker.RemoveEtcHostsBlock(); err != nil {
		log.Printf("Warning cleaning /etc/hosts: %v", err)
	} else {
		fmt.Println("✓ Removed DevFocus OS website block entries from /etc/hosts.")
	}

	macos.UntrustRootCA(filepath.Join(*dataDir, "certs", "ca.crt"))
	fmt.Println("✓ Removed local Root CA from System Keychain.")

	_ = os.RemoveAll(*dataDir)
	_ = os.Remove(macos.InstalledBinary)
	fmt.Println("✓ Removed state directory and binary. Uninstall complete.")
}

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	apiURL := fs.String("api", "http://"+state.DefaultControlAddr, "Control server URL")
	_ = fs.Parse(args)

	var snap state.StatusSnapshot
	if err := apiGet(*apiURL+"/api/status", &snap); err != nil {
		fmt.Fprintf(os.Stderr, "Error reaching DevFocus OS daemon at %s: %v\n", *apiURL, err)
		os.Exit(1)
	}

	modeLabel := "DEV_FOCUS (Strict — Programming/CS Only)"
	if !snap.FilteringActive {
		modeLabel = "FREE_SESSION (Other Topics Allowed — Timer Counting Down)"
	}
	fmt.Printf("DevFocus OS Status (%s)\n", snap.Date)
	fmt.Printf("  Mode:               %s\n", modeLabel)
	fmt.Printf("  Daily Remaining:    %s / %s\n", fmtHMS(snap.RemainingSeconds), fmtHMS(snap.TotalBudgetSeconds))
	fmt.Printf("  Interval Remaining: %s / %s\n", fmtHMS(snap.IntervalRemainingSeconds), fmtHMS(snap.IntervalDurationSeconds))
	if snap.CooldownRemainingSeconds > 0 {
		fmt.Printf("  4h Cooldown Left:   %s\n", fmtHMS(snap.CooldownRemainingSeconds))
	}
	if snap.CommitmentLocked {
		fmt.Printf("  Commitment Lock:    ACTIVE until %s (cannot reset/unlock/uninstall)\n", snap.CommitmentLockedUntil)
	}
	fmt.Printf("  Used Today:         %s (Extra unlocked: %s)\n", fmtHMS(snap.UsedSeconds), fmtHMS(snap.ExtraGrantedSeconds))
	fmt.Printf("  Active Non-CS Tabs: %d\n", snap.ActiveNonDevTabs)
	fmt.Printf("  Videos Blocked:     %d  |  Allowed: %d  |  Ads Stripped: %d\n",
		snap.VideosBlockedToday, snap.VideosAllowedToday, snap.AdsBlockedToday)
}

func runLock(args []string) {
	fs := flag.NewFlagSet("lock", flag.ExitOnError)
	apiURL := fs.String("api", "http://"+state.DefaultControlAddr, "Control server URL")
	days := fs.Int64("days", state.DefaultCommitmentLockDays, "Number of days to lock (1-365, default 30)")
	_ = fs.Parse(args)

	fmt.Printf("WARNING: Activating a %d-day Commitment Lock prevents resetting timers, unlocking extra time,\n", *days)
	fmt.Println("weakening rules, unblocking sites, or uninstalling DevFocus OS — EVEN WITH YOUR MASTER PASSWORD.")
	pwd, err := macos.ReadPasswordHidden("Enter Master Password to confirm Commitment Lock: ")
	if err != nil {
		log.Fatalf("Read password: %v", err)
	}

	var snap state.StatusSnapshot
	if err := apiPost(*apiURL+"/api/commitment-lock", map[string]any{
		"password": pwd,
		"days":     *days,
	}, &snap); err != nil {
		fmt.Fprintf(os.Stderr, "✗ Commitment Lock failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Commitment Lock ACTIVE until %s!\n", snap.CommitmentLockedUntil)
}

func runFree(args []string) {
	if len(args) < 1 || (args[0] != "start" && args[0] != "stop") {
		fmt.Fprintln(os.Stderr, "Usage: devfocus-os free [start|stop]")
		os.Exit(1)
	}
	action := args[0]
	fs := flag.NewFlagSet("free", flag.ExitOnError)
	apiURL := fs.String("api", "http://"+state.DefaultControlAddr, "Control server URL")
	_ = fs.Parse(args[1:])

	var snap state.StatusSnapshot
	if err := apiPost(*apiURL+"/api/free/"+action, nil, &snap); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if action == "start" {
		fmt.Printf("✓ Free / Other Mode STARTED. Remaining today: %s\n", fmtHMS(snap.RemainingSeconds))
	} else {
		fmt.Printf("✓ Back to strict DevFocus Mode! Remaining saved for today: %s\n", fmtHMS(snap.RemainingSeconds))
	}
}

func runUnlock(args []string) {
	fs := flag.NewFlagSet("unlock", flag.ExitOnError)
	apiURL := fs.String("api", "http://"+state.DefaultControlAddr, "Control server URL")
	mins := fs.Int64("minutes", 30, "Extra minutes of non-dev time to unlock today")
	startNow := fs.Bool("start", true, "Immediately start Free Mode after unlocking")
	_ = fs.Parse(args)

	pwd, err := macos.ReadPasswordHidden("Enter Master Password: ")
	if err != nil {
		log.Fatalf("Read password: %v", err)
	}

	var snap state.StatusSnapshot
	err = apiPost(*apiURL+"/api/unlock", map[string]any{
		"password": pwd,
		"minutes":  *mins,
		"startNow": *startNow,
	}, &snap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Unlock failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Unlocked +%d minutes! Remaining today: %s\n", *mins, fmtHMS(snap.RemainingSeconds))
}

func runPasswd(args []string) {
	fs := flag.NewFlagSet("passwd", flag.ExitOnError)
	apiURL := fs.String("api", "http://"+state.DefaultControlAddr, "Control server URL")
	_ = fs.Parse(args)

	cur, err := macos.ReadPasswordHidden("Current Master Password: ")
	if err != nil {
		log.Fatalf("Read password: %v", err)
	}
	n1, err := macos.ReadPasswordHidden("New Master Password (min 8 chars): ")
	if err != nil {
		log.Fatalf("Read password: %v", err)
	}
	n2, err := macos.ReadPasswordHidden("Confirm New Master Password: ")
	if err != nil {
		log.Fatalf("Read password: %v", err)
	}
	if n1 != n2 {
		fmt.Fprintln(os.Stderr, "Passwords do not match.")
		os.Exit(1)
	}

	var resp map[string]any
	if err := apiPost(*apiURL+"/api/password", map[string]string{
		"currentPassword": cur,
		"newPassword":     n1,
	}, &resp); err != nil {
		fmt.Fprintf(os.Stderr, "✗ Failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ Master Password updated.")
}

func apiGet(url string, out any) error {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return parseAPIError(body, resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func apiPost(url string, payload any, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	req, err := http.NewRequest(http.MethodPost, url, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(web.ClientHeader, "1")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return parseAPIError(body, resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

func parseAPIError(body []byte, code int) error {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return fmt.Errorf("%s", e.Error)
	}
	return fmt.Errorf("HTTP %d: %s", code, strings.TrimSpace(string(body)))
}

func fmtHMS(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	return fmt.Sprintf("%02dh %02dm %02ds", h, m, s)
}
