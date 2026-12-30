package state

import (
	"testing"
	"time"
)

func TestBudgetLifecycleAndPasswordUnlock(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local)
	store.SetNowFunc(func() time.Time { return now })

	if err := store.SetInitialPassword("secret-pass-99"); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}

	// Default mode is strict DEV_FOCUS with 7200s (2h) remaining
	if !store.IsFilteringActive() {
		t.Fatal("expected filtering active by default")
	}
	if got := store.Status().RemainingSeconds; got != 7200 {
		t.Fatalf("expected 7200s remaining, got %d", got)
	}

	// Start Free Mode, but watch ONLY CS videos -> ZERO seconds drained!
	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession: %v", err)
	}
	for i := 0; i < 60; i++ {
		now = now.Add(3 * time.Second)
		store.TouchActivity()
		store.PauseNonDevActivity()
	}
	if got := store.Status().RemainingSeconds; got != 7200 {
		t.Fatalf("expected CS video to drain 0s, got remaining=%d", got)
	}

	// Now watch non-CS YouTube actively for 30 minutes (heartbeats every 5 seconds)
	store.TouchNonDevActivity()
	for i := 0; i < 360; i++ {
		now = now.Add(5 * time.Second)
		store.TouchNonDevActivity()
	}
	if got := store.Status().RemainingSeconds; got != 5400 {
		t.Fatalf("expected 5400s remaining after 30m non-CS, got %d", got)
	}

	// Pause video / switch to IDE -> timer stops within nonDevActiveWindowSeconds (12s) and does NOT drain for 45 mins!
	store.PauseNonDevActivity()
	now = now.Add(3 * time.Minute)
	store.Tick()
	if got := store.Status().RemainingSeconds; got != 5400 {
		t.Fatalf("expected remaining frozen at 5400s when paused, got %d", got)
	}

	// After 5+ minutes of complete idle, auto-returns to strict DEV_FOCUS
	now = now.Add(10 * time.Minute)
	store.Tick()
	if !store.IsFilteringActive() {
		t.Fatal("expected auto-return to DEV_FOCUS after 5m idle")
	}
	if got := store.Status().RemainingSeconds; got != 5400 {
		t.Fatalf("expected 5400s preserved on idle snap-back, got %d", got)
	}

	// Exhaust remaining 90 minutes actively watching non-CS YouTube
	if _, err := store.StartFreeSession(); err != nil {
		t.Fatalf("StartFreeSession #2: %v", err)
	}
	store.TouchNonDevActivity()
	for i := 0; i < 1085; i++ {
		now = now.Add(5 * time.Second)
		store.TouchNonDevActivity()
	}
	if !store.IsFilteringActive() {
		t.Fatal("expected hard lock back to DEV_FOCUS when 2h budget hits 0")
	}
	if got := store.Status().RemainingSeconds; got != 0 {
		t.Fatalf("expected 0s remaining, got %d", got)
	}

	// Cannot restart Free Mode without Master Password once exhausted
	if _, err := store.StartFreeSession(); err == nil {
		t.Fatal("expected StartFreeSession to fail when 0s remaining")
	}

	// Clock rollback tamper check
	rolledBack := now.Add(-24 * time.Hour)
	store.SetNowFunc(func() time.Time { return rolledBack })
	store.Tick()
	if got := store.Status().RemainingSeconds; got != 0 {
		t.Fatalf("clock rollback bypassed quota! remaining=%d", got)
	}
	store.SetNowFunc(func() time.Time { return now })

	// Wrong password fails
	if _, err := store.UnlockExtraTime("wrong-pass", 30, true); err == nil {
		t.Fatal("expected wrong password to fail")
	}

	// Correct Master Password unlocks +30m
	snap, err := store.UnlockExtraTime("secret-pass-99", 30, true)
	if err != nil {
		t.Fatalf("UnlockExtraTime failed: %v", err)
	}
	if snap.RemainingSeconds != 1800 || snap.FilteringActive {
		t.Fatalf("expected 1800s remaining and Free Mode active, got rem=%d active=%v", snap.RemainingSeconds, snap.FilteringActive)
	}

	// Next day forward rollover resets budget cleanly back to 7200s and DEV_FOCUS
	now = time.Date(2026, 12, 31, 8, 0, 0, 0, time.Local)
	store.Tick()
	snapNext := store.Status()
	if !snapNext.FilteringActive || snapNext.RemainingSeconds != 7200 || snapNext.UsedSeconds != 0 {
		t.Fatalf("expected clean midnight reset, got active=%v rem=%d used=%d", snapNext.FilteringActive, snapNext.RemainingSeconds, snapNext.UsedSeconds)
	}
}

func TestPersistedLockoutAndAntiSpoofTimer(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local)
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
	// Attempt spoofed client pause right after loading non-CS video
	reopened.PauseNonDevActivity()
	reopened.SetNowFunc(func() time.Time { return now.Add(95 * time.Second) }) // +30s
	reopened.Tick()
	if got := reopened.Status().UsedSeconds; got != 30 {
		t.Fatalf("expected server-side hold to charge 30s despite spoofed PauseNonDevActivity, got %d", got)
	}
	// Switching to a verified CS video clears server hold immediately
	reopened.ClearServerNonDevPlayback()
	reopened.SetNowFunc(func() time.Time { return now.Add(125 * time.Second) }) // +30s on CS
	reopened.Tick()
	if got := reopened.Status().UsedSeconds; got != 30 {
		t.Fatalf("expected CS video to pause timer at 30s, got %d", got)
	}
}
