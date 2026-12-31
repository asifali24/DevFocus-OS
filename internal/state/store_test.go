package state

import (
	"fmt"
	"testing"
	"time"

	"devfocus-os/internal/blocker"
	"devfocus-os/internal/topics"
)

func TestBudgetIntervalsCooldownAndPasswordUnlock(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	now := time.Date(2027, 1, 15, 8, 0, 0, 0, time.Local)
	store.SetNowFunc(func() time.Time { return now })

	if err := store.SetInitialPassword("secret-pass-99"); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}

	// Default mode is strict DEV_FOCUS with 7200s (2h) daily, 1800s (30m) interval, 14400s (4h) cooldown
	if !store.IsFilteringActive() {
		t.Fatal("expected filtering active by default")
	}
	st := store.Status()
	if st.RemainingSeconds != 7200 || st.IntervalRemainingSeconds != 1800 || st.CooldownGapSeconds != 14400 {
		t.Fatalf("unexpected defaults: rem=%d intRem=%d cdGap=%d", st.RemainingSeconds, st.IntervalRemainingSeconds, st.CooldownGapSeconds)
	}

	// Start Free Mode, watch ONLY CS videos -> ZERO seconds drained!
	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession: %v", err)
	}
	for i := 0; i < 60; i++ {
		now = now.Add(3 * time.Second)
		store.RecordTabHeartbeat("tab-cs", true, false)
	}
	if got := store.Status().RemainingSeconds; got != 7200 {
		t.Fatalf("expected CS video to drain 0s, got remaining=%d", got)
	}

	// Watch non-CS YouTube for 20 minutes (within 30m interval)
	store.RecordTabHeartbeat("tab-1", true, true)
	for i := 0; i < 240; i++ {
		now = now.Add(5 * time.Second)
		store.RecordTabHeartbeat("tab-1", true, true)
	}
	st = store.Status()
	if st.RemainingSeconds != 6000 || st.IntervalRemainingSeconds != 600 || st.FilteringActive {
		t.Fatalf("expected 6000s daily & 600s interval remaining in Free Mode, got rem=%d intRem=%d active=%v",
			st.RemainingSeconds, st.IntervalRemainingSeconds, st.FilteringActive)
	}

	// Pause video -> timer freezes cleanly
	store.RecordTabHeartbeat("tab-1", true, false)
	now = now.Add(3 * time.Minute)
	store.Tick()
	if got := store.Status().RemainingSeconds; got != 6000 {
		t.Fatalf("expected remaining frozen at 6000s when paused, got %d", got)
	}

	// After 5+ minutes of complete idle, auto-returns to strict DEV_FOCUS without starting 4h cooldown
	now = now.Add(10 * time.Minute)
	store.Tick()
	if !store.IsFilteringActive() {
		t.Fatal("expected auto-return to DEV_FOCUS after 5m idle")
	}

	// Resume same interval and finish the remaining 10 minutes -> hits 30m interval cap -> triggers 4-hour cooldown!
	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession resume interval: %v", err)
	}
	store.RecordTabHeartbeat("tab-1", true, true)
	for i := 0; i < 121; i++ {
		now = now.Add(5 * time.Second)
		store.RecordTabHeartbeat("tab-1", true, true)
	}
	st = store.Status()
	if !st.FilteringActive {
		t.Fatal("expected hard lock back to DEV_FOCUS when 30m interval cap hits")
	}
	if st.RemainingSeconds != 5400 {
		t.Fatalf("expected 5400s daily remaining after 30m interval, got %d", st.RemainingSeconds)
	}
	if st.CooldownRemainingSeconds < 14390 {
		t.Fatalf("expected ~4h (14400s) cooldown active, got %d", st.CooldownRemainingSeconds)
	}

	// Cannot start another Free Mode interval during the 4-hour cooldown!
	now = now.Add(2 * time.Hour)
	if _, err := store.StartFreeSession(); err == nil {
		t.Fatal("expected StartFreeSession to fail during 4-hour cooldown")
	}

	// Clock rollback during cooldown MUST NOT clear cooldown!
	rolledBack := now.Add(-6 * time.Hour)
	store.SetNowFunc(func() time.Time { return rolledBack })
	store.Tick()
	if _, err := store.StartFreeSession(); err == nil {
		t.Fatal("SECURITY FAILURE: clock rollback bypassed 4-hour cooldown!")
	}
	store.SetNowFunc(func() time.Time { return now })

	// Advance past 4-hour cooldown -> next 30m interval unlocks cleanly!
	now = now.Add(2*time.Hour + 5*time.Second)
	store.Tick()
	if got := store.Status().CooldownRemainingSeconds; got != 0 {
		t.Fatalf("expected cooldown expired, got %d", got)
	}
	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("expected StartFreeSession to succeed after 4h cooldown, got: %v", err)
	}
	if got := store.Status().IntervalRemainingSeconds; got != 1800 {
		t.Fatalf("expected fresh 1800s interval after cooldown, got %d", got)
	}

	// Burn intervals 2, 3, and 4 (remaining 90m) with 4h gaps between them to exhaust 2h daily limit
	for intervalIdx := 0; intervalIdx < 3; intervalIdx++ {
		if intervalIdx > 0 {
			now = now.Add(4*time.Hour + 10*time.Second)
			if _, err := store.StartFreeSession(); err != nil {
				t.Fatalf("StartFreeSession interval %d: %v", intervalIdx+2, err)
			}
		}
		store.RecordTabHeartbeat("tab-1", true, true)
		for i := 0; i < 361; i++ {
			now = now.Add(5 * time.Second)
			store.RecordTabHeartbeat("tab-1", true, true)
		}
	}

	if got := store.Status().RemainingSeconds; got != 0 {
		t.Fatalf("expected 0s daily remaining after 4x30m intervals, got %d", got)
	}

	// Wrong password fails
	if _, err := store.UnlockExtraTime("wrong-pass", 30, true); err == nil {
		t.Fatal("expected wrong password to fail")
	}

	// Correct Master Password unlocks +30m when Commitment Lock is NOT active
	snap, err := store.UnlockExtraTime("secret-pass-99", 30, true)
	if err != nil {
		t.Fatalf("UnlockExtraTime failed: %v", err)
	}
	if snap.RemainingSeconds != 1800 || snap.FilteringActive {
		t.Fatalf("expected 1800s remaining and Free Mode active, got rem=%d active=%v", snap.RemainingSeconds, snap.FilteringActive)
	}

	// Next day forward rollover resets budget cleanly back to 7200s and DEV_FOCUS
	now = time.Date(2027, 1, 17, 8, 0, 0, 0, time.Local)
	store.Tick()
	snapNext := store.Status()
	if !snapNext.FilteringActive || snapNext.RemainingSeconds != 7200 || snapNext.UsedSeconds != 0 {
		t.Fatalf("expected clean midnight reset, got active=%v rem=%d used=%d", snapNext.FilteringActive, snapNext.RemainingSeconds, snapNext.UsedSeconds)
	}
}

func TestMultiScreenMultiTabTracking(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2027, 1, 15, 10, 0, 0, 0, time.Local)
	store.SetNowFunc(func() time.Time { return now })

	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession: %v", err)
	}

	// Screen 1 plays CS video (nonDev=false), Screen 2 plays non-CS video (nonDev=true)
	// Timer MUST keep counting down 1x real time and Screen 1 MUST NOT pause Screen 2!
	for i := 0; i < 12; i++ {
		now = now.Add(5 * time.Second)
		store.RecordTabHeartbeat("screen-1-cs", true, false)
		store.RecordTabHeartbeat("screen-2-vlog", true, true)
		store.RecordTabHeartbeat("screen-1-cs", true, false) // CS tab heartbeat right after non-CS!
	}

	st := store.Status()
	if !st.TimerTicking || st.ActiveNonDevTabs != 1 {
		t.Fatalf("expected TimerTicking=true and ActiveNonDevTabs=1, got ticking=%v tabs=%d", st.TimerTicking, st.ActiveNonDevTabs)
	}
	if st.UsedSeconds != 55 && st.UsedSeconds != 60 {
		t.Fatalf("expected ~60s drained across 12x5s steps, got %d", st.UsedSeconds)
	}
	usedBeforeTwoScreens := st.UsedSeconds

	// Both Screen 1 and Screen 2 playing non-CS simultaneously -> must charge 1x real time (NOT 2x!)
	for i := 0; i < 6; i++ {
		now = now.Add(5 * time.Second)
		store.RecordTabHeartbeat("screen-1-vlog", true, true)
		store.RecordTabHeartbeat("screen-2-vlog", true, true)
	}
	st = store.Status()
	if st.ActiveNonDevTabs != 2 {
		t.Fatalf("expected 2 active non-CS tabs, got %d", st.ActiveNonDevTabs)
	}
	delta := st.UsedSeconds - usedBeforeTwoScreens
	if delta != 30 {
		t.Fatalf("expected exactly 30s (1x real time) for 2 simultaneous non-CS screens, got %d", delta)
	}

	// Both screens pause/switch to CS -> timer pauses immediately
	store.RecordTabHeartbeat("screen-1-vlog", true, false)
	store.RecordTabHeartbeat("screen-2-vlog", true, false)
	st = store.Status()
	if st.TimerTicking || st.ActiveNonDevTabs != 0 {
		t.Fatalf("expected timer paused when all tabs stop non-CS, got ticking=%v tabs=%d", st.TimerTicking, st.ActiveNonDevTabs)
	}

	// Security check: flooding 100 distinct tabIds stays bounded at maxTrackedTabs
	for i := 0; i < 100; i++ {
		store.RecordTabHeartbeat(fmt.Sprintf("flood-%d", i), true, true)
	}
	if len(store.activeTabs) > maxTrackedTabs {
		t.Fatalf("SECURITY FAILURE: activeTabs exceeded memory cap (%d > %d)", len(store.activeTabs), maxTrackedTabs)
	}
}

func TestCommitmentLock30DaysEnforcement(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2027, 1, 15, 9, 0, 0, 0, time.Local)
	store.SetNowFunc(func() time.Time { return now })

	const pwd = "super-master-pass"
	if err := store.SetInitialPassword(pwd); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}

	// Activate 30-day Commitment Lock
	snap, err := store.ActivateCommitmentLock(pwd, 30)
	if err != nil {
		t.Fatalf("ActivateCommitmentLock: %v", err)
	}
	if !snap.CommitmentLocked || snap.CommitmentRemainingSeconds != 30*86400 {
		t.Fatalf("expected 30d commitment lock active, got locked=%v rem=%d", snap.CommitmentLocked, snap.CommitmentRemainingSeconds)
	}

	// 1. Cannot unlock extra time even with valid Master Password!
	if _, err := store.UnlockExtraTime(pwd, 30, true); err == nil {
		t.Fatal("SECURITY FAILURE: UnlockExtraTime succeeded during 30-day Commitment Lock!")
	}

	// 2. Cannot uninstall even with valid Master Password!
	if err := store.VerifyUninstallAllowed(pwd); err == nil {
		t.Fatal("SECURITY FAILURE: VerifyUninstallAllowed succeeded during 30-day Commitment Lock!")
	}

	// 3. Cannot shorten Commitment Lock (30d -> 5d rejected)
	if _, err := store.ActivateCommitmentLock(pwd, 5); err == nil {
		t.Fatal("SECURITY FAILURE: shortened Commitment Lock from 30d to 5d!")
	}

	// 4. Cannot weaken ANY rule in UpdateConfig even with valid Master Password!
	cfg := store.Config()
	baseParams := ConfigUpdateParams{
		DailyLimitMinutes: cfg.DailyFreeLimitSeconds / 60,
		IntervalMinutes:   cfg.IntervalDurationSeconds / 60,
		CooldownMinutes:   cfg.CooldownGapSeconds / 60,
		AutoPauseMinutes:  cfg.AutoPauseIdleSeconds / 60,
		Filter:            cfg.Filter,
		Sites:             &cfg.Sites,
	}

	// 4a. Increasing daily limit blocked
	p := baseParams
	p.DailyLimitMinutes = 180
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: increased daily limit during Commitment Lock!")
	}
	// 4b. Increasing interval duration blocked
	p = baseParams
	p.IntervalMinutes = 60
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: increased interval duration during Commitment Lock!")
	}
	// 4c. Shortening 4h cooldown blocked
	p = baseParams
	p.CooldownMinutes = 60
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: shortened 4h cooldown during Commitment Lock!")
	}
	// 4d. Adding custom topic bypass blocked
	p = baseParams
	p.Filter.CustomTopics = []topics.CustomTopic{{ID: "movies", Label: "Movies", Enabled: true}}
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: added custom topic bypass during Commitment Lock!")
	}
	// 4e. Unblocking Social Media / OTT blocked
	p = baseParams
	relaxedSites := blocker.SiteBlockSettings{BlockSocialMedia: false, BlockOTT: true, BlockDistractions: true}
	p.Sites = &relaxedSites
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: unblocked Social Media during Commitment Lock!")
	}

	// 5. STRICTER changes ARE still allowed while locked (e.g., adding a custom blocked domain or lowering daily limit)
	stricterSites := cfg.Sites
	stricterSites.CustomBlockedDomains = []string{"example-distraction.com"}
	p = baseParams
	p.DailyLimitMinutes = 90
	p.Sites = &stricterSites
	if _, err := store.UpdateConfig(pwd, p); err != nil {
		t.Fatalf("expected stricter config update to succeed while locked, got: %v", err)
	}
	// Now removing that newly added custom blocked domain is blocked!
	p = baseParams
	p.DailyLimitMinutes = 90
	emptyCustom := cfg.Sites
	emptyCustom.CustomBlockedDomains = nil
	p.Sites = &emptyCustom
	if _, err := store.UpdateConfig(pwd, p); err == nil {
		t.Fatal("SECURITY FAILURE: removed custom blocked domain during Commitment Lock!")
	}

	// 6. Persists across daemon restart AND clock rollback!
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	reopened.SetNowFunc(func() time.Time { return now.Add(-10 * 24 * time.Hour) })
	if !reopened.Status().CommitmentLocked {
		t.Fatal("SECURITY FAILURE: Commitment Lock lost on restart/clock rollback!")
	}

	// 7. After 30 days + 1 minute pass, Commitment Lock expires cleanly
	reopened.SetNowFunc(func() time.Time { return now.Add(30*24*time.Hour + time.Minute) })
	if reopened.Status().CommitmentLocked {
		t.Fatal("expected Commitment Lock to expire after 30 days")
	}
	if err := reopened.VerifyUninstallAllowed(pwd); err != nil {
		t.Fatalf("expected uninstall allowed after 30-day lock expiry, got: %v", err)
	}
}

func TestPersistedLockoutAndAntiSpoofTimer(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.Local)
	store.SetNowFunc(func() time.Time { return now })

	// Enforce 8-char minimum password length
	if err := store.SetInitialPassword("short6"); err == nil {
		t.Fatal("expected 6-char password to be rejected under 8-char policy")
	}
	if err := store.SetInitialPassword("strong-pass-2026"); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}

	// Trigger 5 failed password attempts -> 60s lockout persisted to disk
	for i := 0; i < 5; i++ {
		if err := store.VerifyMasterPassword("wrong-attempt"); err == nil {
			t.Fatal("expected wrong password error")
		}
	}

	// Simulate daemon restart by reopening store from disk — lockout MUST persist!
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	reopened.SetNowFunc(func() time.Time { return now.Add(10 * time.Second) })
	if err := reopened.VerifyMasterPassword("strong-pass-2026"); err == nil {
		t.Fatal("SECURITY FAILURE: persisted brute-force lockout was lost on daemon restart!")
	}

	// After 61s lockout expires, correct password succeeds and resets lockout level
	reopened.SetNowFunc(func() time.Time { return now.Add(65 * time.Second) })
	if err := reopened.VerifyMasterPassword("strong-pass-2026"); err != nil {
		t.Fatalf("expected valid password after lockout expiry, got: %v", err)
	}

	// Server-side non-CS hold prevents client heartbeat spoofing from pausing non-CS timer
	if _, err := reopened.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession: %v", err)
	}
	reopened.TouchServerNonDevPlayback()
	reopened.PauseNonDevActivity()
	reopened.SetNowFunc(func() time.Time { return now.Add(95 * time.Second) }) // +30s
	reopened.Tick()
	if got := reopened.Status().UsedSeconds; got != 30 {
		t.Fatalf("expected server-side hold to charge 30s despite spoofed PauseNonDevActivity, got %d", got)
	}
	reopened.ClearServerNonDevPlayback()
	reopened.SetNowFunc(func() time.Time { return now.Add(125 * time.Second) }) // +30s on CS
	reopened.Tick()
	if got := reopened.Status().UsedSeconds; got != 30 {
		t.Fatalf("expected CS video to pause timer at 30s, got %d", got)
	}
}
