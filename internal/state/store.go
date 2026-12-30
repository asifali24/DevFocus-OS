package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"devfocus-os/internal/auth"
	"devfocus-os/internal/matcher"
	"devfocus-os/internal/topics"
)

const (
	DefaultDailyFreeLimitSeconds = 7200 // 2 hours per day
	DefaultAutoPauseIdleSeconds  = 300  // 5 minutes of total inactivity returns to DevFocus
	nonDevActiveWindowSeconds    = 12   // Timer ticks while non-CS YouTube is active within last 12s
	serverNonDevHoldSeconds      = 45   // Server-side anti-spoof window when proxy sees non-CS video playback
	maxAuthFailuresBeforeLockout = 5
	DefaultProxyAddr             = "127.0.0.1:8787"
	DefaultControlAddr           = "127.0.0.1:8788"

	ModeDevFocus    = "dev_focus"
	ModeFreeSession = "free_session"
)

// Config is persisted in config.json (protected by master password).
type Config struct {
	PasswordHash          string                `json:"passwordHash"`
	DailyFreeLimitSeconds int64                 `json:"dailyFreeLimitSeconds"`
	AutoPauseIdleSeconds  int64                 `json:"autoPauseIdleSeconds"`
	ProxyAddr             string                `json:"proxyAddr"`
	ControlAddr           string                `json:"controlAddr"`
	EnforceSystemProxy    bool                  `json:"enforceSystemProxy"`
	Filter                topics.FilterSettings `json:"filter"`
}

// BudgetState is persisted in state.json (root-owned tamper-resistant ledger).
type BudgetState struct {
	Date                string `json:"date"`
	UsedSeconds         int64  `json:"usedSeconds"`
	ExtraGrantedSeconds int64  `json:"extraGrantedSeconds"`
	Mode                string `json:"mode"`
	SessionStartedUnix  int64  `json:"sessionStartedUnix"`
	LastTickUnix           int64  `json:"lastTickUnix"`
	LastActivityUnix       int64  `json:"lastActivityUnix"`
	LastNonDevActivityUnix int64  `json:"lastNonDevActivityUnix"`
	ServerNonDevUntilUnix  int64  `json:"serverNonDevUntilUnix"`
	LastSeenUnix           int64  `json:"lastSeenUnix"`
	FailedAuthAttempts     int    `json:"failedAuthAttempts"`
	AuthLockoutLevel       int    `json:"authLockoutLevel"`
	AuthLockedUntilUnix    int64  `json:"authLockedUntilUnix"`
	AdsBlockedToday        int64  `json:"adsBlockedToday"`
	VideosBlockedToday  int64  `json:"videosBlockedToday"`
	VideosAllowedToday  int64  `json:"videosAllowedToday"`
}

// ActivityEntry logs recent video filtering decisions for transparency in the dashboard.
type ActivityEntry struct {
	Timestamp string `json:"timestamp"`
	Title     string `json:"title"`
	Channel   string `json:"channel"`
	Allow     bool   `json:"allow"`
	Reason    string `json:"reason"`
	MatchedBy string `json:"matchedBy,omitempty"`
	Mode      string `json:"mode"`
}

// StatusSnapshot is the safe read-only view served to the UI, YouTube pill, and CLI.
type StatusSnapshot struct {
	Date                  string                `json:"date"`
	Mode                  string                `json:"mode"`
	FilteringActive       bool                  `json:"filteringActive"`
	TimerTicking          bool                  `json:"timerTicking"`
	DailyLimitSeconds     int64                 `json:"dailyLimitSeconds"`
	ExtraGrantedSeconds   int64                 `json:"extraGrantedSeconds"`
	TotalBudgetSeconds    int64                 `json:"totalBudgetSeconds"`
	UsedSeconds           int64                 `json:"usedSeconds"`
	RemainingSeconds      int64                 `json:"remainingSeconds"`
	AutoPauseIdleSeconds  int64                 `json:"autoPauseIdleSeconds"`
	AdsBlockedToday       int64                 `json:"adsBlockedToday"`
	VideosBlockedToday    int64                 `json:"videosBlockedToday"`
	VideosAllowedToday    int64                 `json:"videosAllowedToday"`
	Filter                topics.FilterSettings `json:"filter"`
	RecentActivity        []ActivityEntry       `json:"recentActivity"`
	PasswordConfigured    bool                  `json:"passwordConfigured"`
	EnforceSystemProxy    bool                  `json:"enforceSystemProxy"`
}

// DefaultConfig creates a fresh Config with sensible defaults.
func DefaultConfig(passwordHash string) Config {
	return Config{
		PasswordHash:          passwordHash,
		DailyFreeLimitSeconds: DefaultDailyFreeLimitSeconds,
		AutoPauseIdleSeconds:  DefaultAutoPauseIdleSeconds,
		ProxyAddr:             DefaultProxyAddr,
		ControlAddr:           DefaultControlAddr,
		EnforceSystemProxy:    true,
		Filter:                topics.DefaultFilterSettings(),
	}
}

// Store manages thread-safe access to Config, BudgetState, compiled Matcher, and Auth.
type Store struct {
	mu       sync.Mutex
	dataDir  string
	cfg      Config
	st       BudgetState
	compiled *matcher.Compiled
	activity []ActivityEntry
	nowFunc  func() time.Time
}

// Open loads or initializes the Store in dataDir.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dataDir: dataDir,
		nowFunc: time.Now,
	}

	cfgPath := filepath.Join(dataDir, "config.json")
	if raw, err := os.ReadFile(cfgPath); err == nil {
		if err := json.Unmarshal(raw, &s.cfg); err != nil {
			return nil, fmt.Errorf("parse config.json: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		s.cfg = DefaultConfig("")
	} else {
		return nil, fmt.Errorf("read config.json: %w", err)
	}

	// Normalize defaults if zero-valued
	if s.cfg.DailyFreeLimitSeconds <= 0 {
		s.cfg.DailyFreeLimitSeconds = DefaultDailyFreeLimitSeconds
	}
	if s.cfg.AutoPauseIdleSeconds <= 0 {
		s.cfg.AutoPauseIdleSeconds = DefaultAutoPauseIdleSeconds
	}
	if s.cfg.ProxyAddr == "" {
		s.cfg.ProxyAddr = DefaultProxyAddr
	}
	if s.cfg.ControlAddr == "" {
		s.cfg.ControlAddr = DefaultControlAddr
	}

	statePath := filepath.Join(dataDir, "state.json")
	if raw, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(raw, &s.st); err != nil {
			return nil, fmt.Errorf("parse state.json: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		now := s.nowFunc()
		s.st = BudgetState{
			Date:         localDate(now),
			Mode:         ModeDevFocus,
			LastSeenUnix: now.Unix(),
		}
	} else {
		return nil, fmt.Errorf("read state.json: %w", err)
	}

	if s.st.Mode != ModeDevFocus && s.st.Mode != ModeFreeSession {
		s.st.Mode = ModeDevFocus
	}

	s.compiled = matcher.Compile(s.cfg.Filter)
	s.advanceLocked(s.nowFunc())
	_ = s.persistStateLocked()
	return s, nil
}

// SetNowFunc overrides time source (used in unit tests).
func (s *Store) SetNowFunc(fn func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nowFunc = fn
}

func localDate(t time.Time) string {
	return t.Local().Format("2006-01-02")
}

// advanceLocked updates rollover, clock-rollback defense, and active Free Mode countdown.
func (s *Store) advanceLocked(now time.Time) bool {
	changed := false
	nowUnix := now.Unix()
	today := localDate(now)

	// Guard against system clock rollback tampering:
	// Only allow daily reset if wall-clock moved forward past the last observed timestamp.
	if s.st.Date != today {
		if s.st.LastSeenUnix == 0 || nowUnix >= s.st.LastSeenUnix {
			s.st.Date = today
			s.st.UsedSeconds = 0
			s.st.ExtraGrantedSeconds = 0
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastActivityUnix = 0
			s.st.AdsBlockedToday = 0
			s.st.VideosBlockedToday = 0
			s.st.VideosAllowedToday = 0
			changed = true
		}
	}

	if nowUnix > s.st.LastSeenUnix {
		s.st.LastSeenUnix = nowUnix
	}

	if s.st.Mode == ModeFreeSession {
		if s.st.LastTickUnix == 0 {
			s.st.LastTickUnix = nowUnix
		}
		if s.st.LastActivityUnix == 0 {
			s.st.LastActivityUnix = nowUnix
		}

		// Only charge seconds when actively watching NON-CS YouTube content (either via heartbeat or server-side proxy hold).
		activeUntil := int64(0)
		if s.st.LastNonDevActivityUnix > 0 {
			activeUntil = s.st.LastNonDevActivityUnix + nonDevActiveWindowSeconds
		}
		if s.st.ServerNonDevUntilUnix > activeUntil {
			activeUntil = s.st.ServerNonDevUntilUnix
		}
		if activeUntil > 0 && nowUnix > s.st.LastTickUnix {
			chargeEnd := nowUnix
			if activeUntil < chargeEnd {
				chargeEnd = activeUntil
			}
			if chargeEnd > s.st.LastTickUnix {
				s.st.UsedSeconds += chargeEnd - s.st.LastTickUnix
				changed = true
			}
		}
		if nowUnix > s.st.LastTickUnix {
			s.st.LastTickUnix = nowUnix
		}

		// Auto-return to strict DevFocus if completely idle beyond threshold
		if s.cfg.AutoPauseIdleSeconds > 0 && nowUnix-s.st.LastActivityUnix >= s.cfg.AutoPauseIdleSeconds {
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastNonDevActivityUnix = 0
			s.st.ServerNonDevUntilUnix = 0
			changed = true
		}

		total := s.totalBudgetLocked()
		if s.st.UsedSeconds >= total {
			s.st.UsedSeconds = total
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastNonDevActivityUnix = 0
			s.st.ServerNonDevUntilUnix = 0
			changed = true
		}
	}

	return changed
}

func (s *Store) totalBudgetLocked() int64 {
	total := s.cfg.DailyFreeLimitSeconds + s.st.ExtraGrantedSeconds
	if total < 0 {
		return 0
	}
	return total
}

func (s *Store) remainingLocked() int64 {
	rem := s.totalBudgetLocked() - s.st.UsedSeconds
	if rem < 0 {
		return 0
	}
	return rem
}

// Tick advances the timer and persists state if anything changed.
func (s *Store) Tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.advanceLocked(s.nowFunc()) {
		_ = s.persistStateLocked()
	}
}

// TouchActivity records general YouTube activity (prevents idle snap-back without charging CS time).
func (s *Store) TouchActivity() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
	}
}

// TouchNonDevActivity marks that the user is actively watching/browsing NON-CS YouTube content.
func (s *Store) TouchNonDevActivity() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
		s.st.LastNonDevActivityUnix = now.Unix()
	}
}

// TouchServerNonDevPlayback is called by the proxy itself when a non-CS video plays in Free Mode.
// Sets a server-side hold window so client-side heartbeat spoofing cannot pause the clock on non-CS videos.
func (s *Store) TouchServerNonDevPlayback() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
		s.st.LastNonDevActivityUnix = now.Unix()
		s.st.ServerNonDevUntilUnix = now.Unix() + serverNonDevHoldSeconds
	}
}

// ClearServerNonDevPlayback is called by the proxy when a verified CS/dev video loads in Free Mode.
func (s *Store) ClearServerNonDevPlayback() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
		s.st.LastNonDevActivityUnix = 0
		s.st.ServerNonDevUntilUnix = 0
		s.st.LastTickUnix = now.Unix()
	}
}

// PauseNonDevActivity pauses client-heartbeat ticking (respects active server-side non-CS hold).
func (s *Store) PauseNonDevActivity() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastNonDevActivityUnix = 0
		s.st.LastTickUnix = now.Unix()
	}
}

func (s *Store) isTimerTickingLocked(now time.Time) bool {
	if s.st.Mode != ModeFreeSession {
		return false
	}
	nowUnix := now.Unix()
	if s.st.ServerNonDevUntilUnix > nowUnix {
		return true
	}
	if s.st.LastNonDevActivityUnix > 0 && nowUnix-s.st.LastNonDevActivityUnix <= nonDevActiveWindowSeconds {
		return true
	}
	return false
}

// IsFilteringActive returns true when DevFocus strict filtering must be enforced.
func (s *Store) IsFilteringActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.advanceLocked(s.nowFunc()) {
		_ = s.persistStateLocked()
	}
	return s.st.Mode != ModeFreeSession
}

// Matcher returns the current compiled matcher.
func (s *Store) Matcher() *matcher.Compiled {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.compiled
}

// Config returns a copy of the current config (without leaking anything externally).
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Status returns a full snapshot for UI/API/CLI.
func (s *Store) Status() StatusSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.advanceLocked(s.nowFunc()) {
		_ = s.persistStateLocked()
	}
	actCopy := make([]ActivityEntry, len(s.activity))
	copy(actCopy, s.activity)

	total := s.totalBudgetLocked()
	rem := s.remainingLocked()

	return StatusSnapshot{
		Date:                 s.st.Date,
		Mode:                 s.st.Mode,
		FilteringActive:      s.st.Mode != ModeFreeSession,
		TimerTicking:         s.isTimerTickingLocked(s.nowFunc()),
		DailyLimitSeconds:    s.cfg.DailyFreeLimitSeconds,
		ExtraGrantedSeconds:  s.st.ExtraGrantedSeconds,
		TotalBudgetSeconds:   total,
		UsedSeconds:          s.st.UsedSeconds,
		RemainingSeconds:     rem,
		AutoPauseIdleSeconds: s.cfg.AutoPauseIdleSeconds,
		AdsBlockedToday:      s.st.AdsBlockedToday,
		VideosBlockedToday:   s.st.VideosBlockedToday,
		VideosAllowedToday:   s.st.VideosAllowedToday,
		Filter:               s.cfg.Filter,
		RecentActivity:       actCopy,
		PasswordConfigured:   s.cfg.PasswordHash != "",
		EnforceSystemProxy:   s.cfg.EnforceSystemProxy,
	}
}

// StartFreeSession starts consuming the daily 2h allowance for non-dev topics.
func (s *Store) StartFreeSession() (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if s.remainingLocked() <= 0 {
		return StatusSnapshot{}, errors.New("daily 2-hour non-dev allowance exhausted; master password required to unlock extra time")
	}

	if s.st.Mode != ModeFreeSession {
		s.st.Mode = ModeFreeSession
		s.st.SessionStartedUnix = now.Unix()
		s.st.LastTickUnix = now.Unix()
		s.st.LastActivityUnix = now.Unix()
		s.st.LastNonDevActivityUnix = 0 // Only starts ticking once non-CS YouTube is actually playing/open
		if err := s.persistStateLocked(); err != nil {
			return StatusSnapshot{}, err
		}
	}
	return s.snapshotLocked(), nil
}

// StopFreeSession immediately returns to strict DevFocus mode and preserves remaining budget.
func (s *Store) StopFreeSession() (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if s.st.Mode != ModeDevFocus {
		s.st.Mode = ModeDevFocus
		s.st.SessionStartedUnix = 0
		s.st.LastTickUnix = 0
		s.st.LastNonDevActivityUnix = 0
		s.st.ServerNonDevUntilUnix = 0
		if err := s.persistStateLocked(); err != nil {
			return StatusSnapshot{}, err
		}
	}
	return s.snapshotLocked(), nil
}

// UnlockExtraTime verifies the master password and adds extraMinutes to today's Free Mode pool,
// optionally starting Free Mode immediately.
func (s *Store) UnlockExtraTime(password string, extraMinutes int64, startNow bool) (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return StatusSnapshot{}, err
	}
	if extraMinutes <= 0 || extraMinutes > 720 {
		return StatusSnapshot{}, errors.New("extra minutes must be between 1 and 720")
	}

	s.st.ExtraGrantedSeconds += extraMinutes * 60
	if startNow {
		s.st.Mode = ModeFreeSession
		s.st.SessionStartedUnix = now.Unix()
		s.st.LastTickUnix = now.Unix()
		s.st.LastActivityUnix = now.Unix()
	}
	if err := s.persistStateLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	return s.snapshotLocked(), nil
}

// UpdateConfig verifies the master password and updates filter/limit settings.
func (s *Store) UpdateConfig(password string, dailyLimitMinutes int64, autoPauseMinutes int64, filter topics.FilterSettings) (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return StatusSnapshot{}, err
	}

	if dailyLimitMinutes >= 0 && dailyLimitMinutes <= 720 {
		s.cfg.DailyFreeLimitSeconds = dailyLimitMinutes * 60
	}
	if autoPauseMinutes >= 1 && autoPauseMinutes <= 120 {
		s.cfg.AutoPauseIdleSeconds = autoPauseMinutes * 60
	}
	s.cfg.Filter = filter
	s.compiled = matcher.Compile(s.cfg.Filter)

	// Re-check if lowering daily limit should snap back to DevFocus
	s.advanceLocked(now)

	if err := s.persistConfigLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	if err := s.persistStateLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	return s.snapshotLocked(), nil
}

// SetInitialPassword sets the master password when none is configured yet (used during install).
func (s *Store) SetInitialPassword(password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.PasswordHash != "" {
		return errors.New("password already configured; use ChangePassword")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	s.cfg.PasswordHash = hash
	return s.persistConfigLocked()
}

// ChangePassword verifies currentPassword and updates to newPassword.
func (s *Store) ChangePassword(currentPassword, newPassword string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	if err := s.verifyPasswordLocked(currentPassword, now); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	s.cfg.PasswordHash = hash
	return s.persistConfigLocked()
}

// VerifyMasterPassword checks password (used by uninstall and CLI).
func (s *Store) VerifyMasterPassword(password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verifyPasswordLocked(password, s.nowFunc())
}

func (s *Store) verifyPasswordLocked(password string, now time.Time) error {
	if s.cfg.PasswordHash == "" {
		return errors.New("master password not configured")
	}
	nowUnix := now.Unix()
	if s.st.AuthLockedUntilUnix > nowUnix {
		waitSec := s.st.AuthLockedUntilUnix - nowUnix
		return fmt.Errorf("too many wrong password attempts; try again in %ds", waitSec)
	}

	if auth.VerifyPassword(password, s.cfg.PasswordHash) {
		if s.st.FailedAuthAttempts != 0 || s.st.AuthLockoutLevel != 0 || s.st.AuthLockedUntilUnix != 0 {
			s.st.FailedAuthAttempts = 0
			s.st.AuthLockoutLevel = 0
			s.st.AuthLockedUntilUnix = 0
			_ = s.persistStateLocked()
		}
		return nil
	}

	s.st.FailedAuthAttempts++
	if s.st.FailedAuthAttempts >= maxAuthFailuresBeforeLockout {
		s.st.FailedAuthAttempts = 0
		s.st.AuthLockoutLevel++
		lockSec := auth.LockoutDurationSeconds(s.st.AuthLockoutLevel)
		s.st.AuthLockedUntilUnix = nowUnix + lockSec
		_ = s.persistStateLocked()
		return fmt.Errorf("too many wrong password attempts; try again in %ds", lockSec)
	}
	_ = s.persistStateLocked()
	return errors.New("incorrect master password")
}

// RecordVideoDecision logs an allowed or blocked video for the live dashboard.
func (s *Store) RecordVideoDecision(title, channel string, dec matcher.Decision, mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if dec.Allow {
		s.st.VideosAllowedToday++
	} else {
		s.st.VideosBlockedToday++
	}

	entry := ActivityEntry{
		Timestamp: now.Local().Format("15:04:05"),
		Title:     title,
		Channel:   channel,
		Allow:     dec.Allow,
		Reason:    dec.Reason,
		MatchedBy: dec.MatchedBy,
		Mode:      mode,
	}
	s.activity = append([]ActivityEntry{entry}, s.activity...)
	if len(s.activity) > 50 {
		s.activity = s.activity[:50]
	}
}

// RecordAdsBlocked increments the daily blocked ads counter.
func (s *Store) RecordAdsBlocked(n int64) {
	if n <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.AdsBlockedToday += n
}

func (s *Store) snapshotLocked() StatusSnapshot {
	actCopy := make([]ActivityEntry, len(s.activity))
	copy(actCopy, s.activity)
	return StatusSnapshot{
		Date:                 s.st.Date,
		Mode:                 s.st.Mode,
		FilteringActive:      s.st.Mode != ModeFreeSession,
		TimerTicking:         s.isTimerTickingLocked(s.nowFunc()),
		DailyLimitSeconds:    s.cfg.DailyFreeLimitSeconds,
		ExtraGrantedSeconds:  s.st.ExtraGrantedSeconds,
		TotalBudgetSeconds:   s.totalBudgetLocked(),
		UsedSeconds:          s.st.UsedSeconds,
		RemainingSeconds:     s.remainingLocked(),
		AutoPauseIdleSeconds: s.cfg.AutoPauseIdleSeconds,
		AdsBlockedToday:      s.st.AdsBlockedToday,
		VideosBlockedToday:   s.st.VideosBlockedToday,
		VideosAllowedToday:   s.st.VideosAllowedToday,
		Filter:               s.cfg.Filter,
		RecentActivity:       actCopy,
		PasswordConfigured:   s.cfg.PasswordHash != "",
		EnforceSystemProxy:   s.cfg.EnforceSystemProxy,
	}
}

func (s *Store) persistConfigLocked() error {
	return writeJSONAtomic(filepath.Join(s.dataDir, "config.json"), s.cfg, 0o600)
}

func (s *Store) persistStateLocked() error {
	return writeJSONAtomic(filepath.Join(s.dataDir, "state.json"), s.st, 0o600)
}

func writeJSONAtomic(path string, v any, mode os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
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
	return os.Rename(tmpName, path)
}
