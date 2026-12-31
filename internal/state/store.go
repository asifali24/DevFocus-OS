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
	"devfocus-os/internal/blocker"
	"devfocus-os/internal/matcher"
	"devfocus-os/internal/topics"
)

const (
	DefaultDailyFreeLimitSeconds   = 7200  // 2 hours per day total
	DefaultIntervalDurationSeconds = 1800  // 30 minutes max per interval (cannot burn 2h in 1 go)
	DefaultCooldownGapSeconds      = 14400 // 4 hours minimum gap between intervals
	DefaultCommitmentLockDays      = 30    // 30 days default commitment lock
	DefaultAutoPauseIdleSeconds    = 300   // 5 minutes of total inactivity returns to DevFocus

	nonDevActiveWindowSeconds    = 12 // Client heartbeat validity window
	tabStaleWindowSeconds        = 18 // Prune closed/inactive tabs after 18s
	maxTrackedTabs               = 64 // Memory cap against malicious tabId flooding
	serverNonDevHoldSeconds      = 45 // Server-side anti-spoof window when proxy sees non-CS playback
	maxAuthFailuresBeforeLockout = 5

	DefaultProxyAddr   = "127.0.0.1:8787"
	DefaultControlAddr = "127.0.0.1:8788"

	ModeDevFocus    = "dev_focus"
	ModeFreeSession = "free_session"
)

// Config is persisted in config.json (protected by master password + commitment lock).
type Config struct {
	PasswordHash            string                    `json:"passwordHash"`
	DailyFreeLimitSeconds   int64                     `json:"dailyFreeLimitSeconds"`
	IntervalDurationSeconds int64                     `json:"intervalDurationSeconds"`
	CooldownGapSeconds      int64                     `json:"cooldownGapSeconds"`
	AutoPauseIdleSeconds    int64                     `json:"autoPauseIdleSeconds"`
	ProxyAddr               string                    `json:"proxyAddr"`
	ControlAddr             string                    `json:"controlAddr"`
	EnforceSystemProxy      bool                      `json:"enforceSystemProxy"`
	Filter                  topics.FilterSettings     `json:"filter"`
	Sites                   blocker.SiteBlockSettings `json:"sites"`
}

// BudgetState is persisted in state.json (root-owned tamper-resistant ledger).
type BudgetState struct {
	Date                      string `json:"date"`
	UsedSeconds               int64  `json:"usedSeconds"`
	IntervalUsedSeconds       int64  `json:"intervalUsedSeconds"`
	CooldownUntilUnix         int64  `json:"cooldownUntilUnix"`
	ExtraGrantedSeconds       int64  `json:"extraGrantedSeconds"`
	CommitmentLockedUntilUnix int64  `json:"commitmentLockedUntilUnix"`
	Mode                      string `json:"mode"`
	SessionStartedUnix        int64  `json:"sessionStartedUnix"`
	LastTickUnix              int64  `json:"lastTickUnix"`
	LastActivityUnix          int64  `json:"lastActivityUnix"`
	LastNonDevActivityUnix    int64  `json:"lastNonDevActivityUnix"`
	ServerNonDevUntilUnix     int64  `json:"serverNonDevUntilUnix"`
	LastSeenUnix              int64  `json:"lastSeenUnix"`
	FailedAuthAttempts        int    `json:"failedAuthAttempts"`
	AuthLockoutLevel          int    `json:"authLockoutLevel"`
	AuthLockedUntilUnix       int64  `json:"authLockedUntilUnix"`
	AdsBlockedToday           int64  `json:"adsBlockedToday"`
	VideosBlockedToday        int64  `json:"videosBlockedToday"`
	VideosAllowedToday        int64  `json:"videosAllowedToday"`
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

// StatusSnapshot is the safe read-only view served to the UI, YouTube pill, Menu Bar, and CLI.
type StatusSnapshot struct {
	Date                       string                    `json:"date"`
	Mode                       string                    `json:"mode"`
	FilteringActive            bool                      `json:"filteringActive"`
	TimerTicking               bool                      `json:"timerTicking"`
	ActiveNonDevTabs           int                       `json:"activeNonDevTabs"`
	DailyLimitSeconds          int64                     `json:"dailyLimitSeconds"`
	IntervalDurationSeconds    int64                     `json:"intervalDurationSeconds"`
	IntervalUsedSeconds        int64                     `json:"intervalUsedSeconds"`
	IntervalRemainingSeconds   int64                     `json:"intervalRemainingSeconds"`
	CooldownGapSeconds         int64                     `json:"cooldownGapSeconds"`
	CooldownRemainingSeconds   int64                     `json:"cooldownRemainingSeconds"`
	ExtraGrantedSeconds        int64                     `json:"extraGrantedSeconds"`
	TotalBudgetSeconds         int64                     `json:"totalBudgetSeconds"`
	UsedSeconds                int64                     `json:"usedSeconds"`
	RemainingSeconds           int64                     `json:"remainingSeconds"`
	CommitmentLocked           bool                      `json:"commitmentLocked"`
	CommitmentLockedUntil      string                    `json:"commitmentLockedUntil,omitempty"`
	CommitmentRemainingSeconds int64                     `json:"commitmentRemainingSeconds"`
	AutoPauseIdleSeconds       int64                     `json:"autoPauseIdleSeconds"`
	AdsBlockedToday            int64                     `json:"adsBlockedToday"`
	VideosBlockedToday         int64                     `json:"videosBlockedToday"`
	VideosAllowedToday         int64                     `json:"videosAllowedToday"`
	Filter                     topics.FilterSettings     `json:"filter"`
	Sites                      blocker.SiteBlockSettings `json:"sites"`
	RecentActivity             []ActivityEntry           `json:"recentActivity"`
	PasswordConfigured         bool                      `json:"passwordConfigured"`
	EnforceSystemProxy         bool                      `json:"enforceSystemProxy"`
}

type tabHeartbeat struct {
	LastSeenUnix int64
	Active       bool
	NonDev       bool
}

// DefaultConfig creates a fresh Config with sensible defaults.
func DefaultConfig(passwordHash string) Config {
	return Config{
		PasswordHash:            passwordHash,
		DailyFreeLimitSeconds:   DefaultDailyFreeLimitSeconds,
		IntervalDurationSeconds: DefaultIntervalDurationSeconds,
		CooldownGapSeconds:      DefaultCooldownGapSeconds,
		AutoPauseIdleSeconds:    DefaultAutoPauseIdleSeconds,
		ProxyAddr:               DefaultProxyAddr,
		ControlAddr:             DefaultControlAddr,
		EnforceSystemProxy:      true,
		Filter:                  topics.DefaultFilterSettings(),
		Sites:                   blocker.DefaultSiteBlockSettings(),
	}
}

// Store manages thread-safe access to Config, BudgetState, compiled Matcher, Auth, and Multi-Tab heartbeats.
type Store struct {
	mu         sync.Mutex
	dataDir    string
	cfg        Config
	st         BudgetState
	compiled   *matcher.Compiled
	activity   []ActivityEntry
	activeTabs map[string]tabHeartbeat
	nowFunc    func() time.Time
}

// Open loads or initializes the Store in dataDir.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dataDir:    dataDir,
		activeTabs: make(map[string]tabHeartbeat),
		nowFunc:    time.Now,
	}

	cfgPath := filepath.Join(dataDir, "config.json")
	if raw, err := os.ReadFile(cfgPath); err == nil {
		// Pre-populate defaults so newly added v2 fields (interval, cooldown, site blocking) get safe defaults on upgrade!
		s.cfg = DefaultConfig("")
		if err := json.Unmarshal(raw, &s.cfg); err != nil {
			return nil, fmt.Errorf("parse config.json: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		s.cfg = DefaultConfig("")
	} else {
		return nil, fmt.Errorf("read config.json: %w", err)
	}

	if s.cfg.DailyFreeLimitSeconds <= 0 {
		s.cfg.DailyFreeLimitSeconds = DefaultDailyFreeLimitSeconds
	}
	if s.cfg.IntervalDurationSeconds <= 0 {
		s.cfg.IntervalDurationSeconds = DefaultIntervalDurationSeconds
	}
	if s.cfg.CooldownGapSeconds <= 0 {
		s.cfg.CooldownGapSeconds = DefaultCooldownGapSeconds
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
	s.cfg.Sites.CustomBlockedDomains = blocker.SanitizeCustomDomains(s.cfg.Sites.CustomBlockedDomains)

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

// effectiveNowUnix returns max(nowUnix, LastSeenUnix) so clock rollback cannot bypass daily quotas, cooldowns, or 30-day locks.
func (s *Store) effectiveNowUnixLocked(now time.Time) int64 {
	u := now.Unix()
	if s.st.LastSeenUnix > u {
		return s.st.LastSeenUnix
	}
	return u
}

// advanceLocked updates daily rollover, interval limits, 4h cooldown, clock-rollback defense, and Free Mode countdown.
func (s *Store) advanceLocked(now time.Time) bool {
	changed := false
	nowUnix := now.Unix()
	today := localDate(now)

	// Guard against system clock rollback tampering: only reset day if wall-clock moved forward past LastSeenUnix.
	if s.st.Date != today {
		if s.st.LastSeenUnix == 0 || nowUnix >= s.st.LastSeenUnix {
			s.st.Date = today
			s.st.UsedSeconds = 0
			s.st.IntervalUsedSeconds = 0
			s.st.ExtraGrantedSeconds = 0
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastActivityUnix = 0
			s.st.LastNonDevActivityUnix = 0
			s.st.ServerNonDevUntilUnix = 0
			s.st.AdsBlockedToday = 0
			s.st.VideosBlockedToday = 0
			s.st.VideosAllowedToday = 0
			// Note: CommitmentLockedUntilUnix and CooldownUntilUnix intentionally survive midnight rollover!
			changed = true
		}
	}

	if nowUnix > s.st.LastSeenUnix {
		s.st.LastSeenUnix = nowUnix
	}

	// If cooldown has finished, reset IntervalUsedSeconds for the next interval
	if s.st.CooldownUntilUnix > 0 && nowUnix >= s.st.CooldownUntilUnix && nowUnix >= s.st.LastSeenUnix {
		s.st.CooldownUntilUnix = 0
		s.st.IntervalUsedSeconds = 0
		changed = true
	}

	if s.st.Mode == ModeFreeSession {
		if s.st.LastTickUnix == 0 {
			s.st.LastTickUnix = nowUnix
		}
		if s.st.LastActivityUnix == 0 {
			s.st.LastActivityUnix = nowUnix
		}

		// Charge seconds only while NON-CS content is actively playing on ANY open tab/screen or under server hold.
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
				delta := chargeEnd - s.st.LastTickUnix
				s.st.UsedSeconds += delta
				s.st.IntervalUsedSeconds += delta
				changed = true
			}
		}
		if nowUnix > s.st.LastTickUnix {
			s.st.LastTickUnix = nowUnix
		}

		// Check if current interval cap (default 30 min) is exhausted -> lock to DEV_FOCUS & enforce 4h cooldown!
		if s.cfg.IntervalDurationSeconds > 0 && s.st.IntervalUsedSeconds >= s.cfg.IntervalDurationSeconds {
			over := s.st.IntervalUsedSeconds - s.cfg.IntervalDurationSeconds
			if over > 0 && s.st.UsedSeconds >= over {
				s.st.UsedSeconds -= over
			}
			s.st.IntervalUsedSeconds = s.cfg.IntervalDurationSeconds
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastNonDevActivityUnix = 0
			s.st.ServerNonDevUntilUnix = 0
			s.st.CooldownUntilUnix = s.effectiveNowUnixLocked(now) + s.cfg.CooldownGapSeconds
			changed = true
		}

		// Auto-return to strict DevFocus if completely idle beyond threshold
		if s.st.Mode == ModeFreeSession && s.cfg.AutoPauseIdleSeconds > 0 && nowUnix-s.st.LastActivityUnix >= s.cfg.AutoPauseIdleSeconds {
			s.st.Mode = ModeDevFocus
			s.st.SessionStartedUnix = 0
			s.st.LastTickUnix = 0
			s.st.LastNonDevActivityUnix = 0
			s.st.ServerNonDevUntilUnix = 0
			changed = true
		}

		// Check if daily 2h budget is completely exhausted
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

func (s *Store) intervalRemainingLocked() int64 {
	dailyRem := s.remainingLocked()
	if s.cfg.IntervalDurationSeconds <= 0 {
		return dailyRem
	}
	rem := s.cfg.IntervalDurationSeconds - s.st.IntervalUsedSeconds
	if rem < 0 {
		rem = 0
	}
	if rem > dailyRem {
		return dailyRem
	}
	return rem
}

func (s *Store) cooldownRemainingLocked(now time.Time) int64 {
	if s.st.CooldownUntilUnix <= 0 {
		return 0
	}
	// If clock was rolled back, keep full cooldown active using monotonic LastSeenUnix
	effNow := now.Unix()
	if s.st.LastSeenUnix > effNow {
		effNow = s.st.LastSeenUnix
	}
	rem := s.st.CooldownUntilUnix - effNow
	if rem < 0 {
		return 0
	}
	return rem
}

func (s *Store) commitmentRemainingLocked(now time.Time) int64 {
	if s.st.CommitmentLockedUntilUnix <= 0 {
		return 0
	}
	effNow := now.Unix()
	if s.st.LastSeenUnix > effNow {
		effNow = s.st.LastSeenUnix
	}
	rem := s.st.CommitmentLockedUntilUnix - effNow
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

// NeedsFastTick returns true when Free Mode is active so the daemon ticks every 1s;
// when false (strict DevFocus), the daemon sleeps longer for near-zero idle CPU.
func (s *Store) NeedsFastTick() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.Mode == ModeFreeSession
}

// TouchActivity records general YouTube activity without charging CS time.
func (s *Store) TouchActivity() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
	}
}

// TouchNonDevActivity marks active non-CS playback.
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

// RecordTabHeartbeat tracks multi-window / multi-monitor playback per tabId.
// If ANY open YouTube tab on ANY screen is playing a non-CS video, the timer counts down (1x real time)
// and another tab playing a CS video will NEVER pause it!
func (s *Store) RecordTabHeartbeat(tabID string, active, nonDev bool) StatusSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	nowUnix := now.Unix()
	s.advanceLocked(now)

	tabID = sanitizeTabID(tabID)
	s.pruneTabsLocked(nowUnix)

	if len(s.activeTabs) >= maxTrackedTabs {
		if _, exists := s.activeTabs[tabID]; !exists {
			// Evict oldest tab if cap reached
			var oldestKey string
			var oldestTS int64
			for k, v := range s.activeTabs {
				if oldestKey == "" || v.LastSeenUnix < oldestTS {
					oldestKey = k
					oldestTS = v.LastSeenUnix
				}
			}
			if oldestKey != "" {
				delete(s.activeTabs, oldestKey)
			}
		}
	}

	s.activeTabs[tabID] = tabHeartbeat{
		LastSeenUnix: nowUnix,
		Active:       active,
		NonDev:       nonDev,
	}

	anyActive := false
	anyNonDev := false
	for _, t := range s.activeTabs {
		if t.Active {
			anyActive = true
			if t.NonDev {
				anyNonDev = true
			}
		}
	}

	if s.st.Mode == ModeFreeSession {
		if anyActive {
			s.st.LastActivityUnix = nowUnix
		}
		if anyNonDev {
			s.st.LastNonDevActivityUnix = nowUnix
		} else {
			s.st.LastNonDevActivityUnix = 0
			s.st.LastTickUnix = nowUnix
		}
	}
	return s.snapshotLocked(now)
}

func (s *Store) pruneTabsLocked(nowUnix int64) {
	for k, v := range s.activeTabs {
		if nowUnix-v.LastSeenUnix > tabStaleWindowSeconds {
			delete(s.activeTabs, k)
		}
	}
}

func (s *Store) countActiveNonDevTabsLocked(nowUnix int64) int {
	s.pruneTabsLocked(nowUnix)
	n := 0
	for _, t := range s.activeTabs {
		if t.Active && t.NonDev {
			n++
		}
	}
	return n
}

func sanitizeTabID(raw string) string {
	if len(raw) > 64 {
		raw = raw[:64]
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return "default"
	}
	return string(out)
}

// TouchServerNonDevPlayback sets a server-side hold window when proxy observes non-CS playback in Free Mode.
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

// ClearServerNonDevPlayback clears the server hold when a verified CS/dev video loads in Free Mode.
func (s *Store) ClearServerNonDevPlayback() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)
	if s.st.Mode == ModeFreeSession {
		s.st.LastActivityUnix = now.Unix()
		s.st.ServerNonDevUntilUnix = 0
		if s.countActiveNonDevTabsLocked(now.Unix()) == 0 {
			s.st.LastNonDevActivityUnix = 0
		}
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

// Config returns a copy of the current config.
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Status returns a full snapshot for UI/API/CLI.
func (s *Store) Status() StatusSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	if s.advanceLocked(now) {
		_ = s.persistStateLocked()
	}
	return s.snapshotLocked(now)
}

// StartFreeSession starts a bounded interval (default 30 min) if daily budget remains and 4h cooldown is over.
func (s *Store) StartFreeSession() (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if cd := s.cooldownRemainingLocked(now); cd > 0 {
		h := cd / 3600
		m := (cd % 3600) / 60
		return StatusSnapshot{}, fmt.Errorf("4-hour interval cooldown active — next Free Mode interval unlocks in %dh %02dm", h, m)
	}
	if s.remainingLocked() <= 0 {
		if s.commitmentRemainingLocked(now) > 0 {
			return StatusSnapshot{}, errors.New("daily 2-hour non-dev allowance exhausted (Commitment Lock active — resets at midnight)")
		}
		return StatusSnapshot{}, errors.New("daily 2-hour non-dev allowance exhausted; master password required to unlock extra time")
	}

	if s.st.Mode != ModeFreeSession {
		s.st.Mode = ModeFreeSession
		s.st.SessionStartedUnix = now.Unix()
		s.st.LastTickUnix = now.Unix()
		s.st.LastActivityUnix = now.Unix()
		s.st.LastNonDevActivityUnix = 0
		s.st.ServerNonDevUntilUnix = 0
		if err := s.persistStateLocked(); err != nil {
			return StatusSnapshot{}, err
		}
	}
	return s.snapshotLocked(now), nil
}

// StopFreeSession immediately returns to strict DevFocus mode and preserves remaining interval/daily budget.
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
	return s.snapshotLocked(now), nil
}

// ActivateCommitmentLock locks timer resets, extra-time unlocks, rule weakening, and uninstall for `days` (default 30).
// Even with the Master Password, the lock CANNOT be removed or shortened until it expires!
func (s *Store) ActivateCommitmentLock(password string, days int64) (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return StatusSnapshot{}, err
	}
	if days < 1 || days > 365 {
		return StatusSnapshot{}, errors.New("commitment lock days must be between 1 and 365")
	}
	target := s.effectiveNowUnixLocked(now) + days*86400
	if s.st.CommitmentLockedUntilUnix > 0 && target <= s.st.CommitmentLockedUntilUnix {
		return StatusSnapshot{}, fmt.Errorf("commitment lock is already active until %s and cannot be shortened",
			time.Unix(s.st.CommitmentLockedUntilUnix, 0).Local().Format("2006-01-02 15:04"))
	}
	s.st.CommitmentLockedUntilUnix = target
	if err := s.persistStateLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	return s.snapshotLocked(now), nil
}

// UnlockExtraTime verifies Master Password and adds extraMinutes to today's pool — DENIED while Commitment Lock is active!
func (s *Store) UnlockExtraTime(password string, extraMinutes int64, startNow bool) (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return StatusSnapshot{}, err
	}
	if s.commitmentRemainingLocked(now) > 0 {
		until := time.Unix(s.st.CommitmentLockedUntilUnix, 0).Local().Format("2006-01-02 15:04")
		return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — extra time and timer resets are disabled even with Master Password", until)
	}
	if extraMinutes <= 0 || extraMinutes > 720 {
		return StatusSnapshot{}, errors.New("extra minutes must be between 1 and 720")
	}

	s.st.ExtraGrantedSeconds += extraMinutes * 60
	// Also clear active cooldown only when NOT commitment-locked and explicitly unlocked with Master Password
	if startNow {
		s.st.CooldownUntilUnix = 0
		s.st.IntervalUsedSeconds = 0
		s.st.Mode = ModeFreeSession
		s.st.SessionStartedUnix = now.Unix()
		s.st.LastTickUnix = now.Unix()
		s.st.LastActivityUnix = now.Unix()
	}
	if err := s.persistStateLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	return s.snapshotLocked(now), nil
}

// ConfigUpdateParams holds configurable settings submitted via Dashboard/API.
type ConfigUpdateParams struct {
	DailyLimitMinutes int64
	IntervalMinutes   int64
	CooldownMinutes   int64
	AutoPauseMinutes  int64
	Filter            topics.FilterSettings
	Sites             *blocker.SiteBlockSettings
}

// UpdateConfig verifies Master Password and updates rules — blocks ANY relaxation while Commitment Lock is active!
func (s *Store) UpdateConfig(password string, params ConfigUpdateParams) (StatusSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return StatusSnapshot{}, err
	}

	locked := s.commitmentRemainingLocked(now) > 0
	if locked {
		until := time.Unix(s.st.CommitmentLockedUntilUnix, 0).Local().Format("2006-01-02 15:04")
		if params.DailyLimitMinutes*60 > s.cfg.DailyFreeLimitSeconds {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot increase daily limit", until)
		}
		if params.IntervalMinutes > 0 && params.IntervalMinutes*60 > s.cfg.IntervalDurationSeconds {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot increase interval duration", until)
		}
		if params.CooldownMinutes > 0 && params.CooldownMinutes*60 < s.cfg.CooldownGapSeconds {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot shorten 4h cooldown gap", until)
		}
		if s.cfg.Filter.HideShorts && !params.Filter.HideShorts {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot unhide YouTube Shorts", until)
		}
		if s.cfg.Filter.ExcludeGamingNoise && !params.Filter.ExcludeGamingNoise {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot disable gaming noise filter", until)
		}
		// Prevent bypassing 30-day lock by adding new custom topics or whitelisted channels
		if hasNewTopicsOrChannels(s.cfg.Filter, params.Filter) {
			return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot add new custom topics or trusted channels while locked", until)
		}
		if params.Sites != nil {
			if s.cfg.Sites.BlockSocialMedia && !params.Sites.BlockSocialMedia {
				return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot unblock Social Media", until)
			}
			if s.cfg.Sites.BlockOTT && !params.Sites.BlockOTT {
				return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot unblock OTT streaming", until)
			}
			if s.cfg.Sites.BlockDistractions && !params.Sites.BlockDistractions {
				return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot unblock Distraction sites", until)
			}
			if removedAnyDomain(s.cfg.Sites.CustomBlockedDomains, blocker.SanitizeCustomDomains(params.Sites.CustomBlockedDomains)) {
				return StatusSnapshot{}, fmt.Errorf("commitment lock active until %s — cannot remove blocked domains while locked", until)
			}
		}
	}

	if params.DailyLimitMinutes >= 0 && params.DailyLimitMinutes <= 720 {
		s.cfg.DailyFreeLimitSeconds = params.DailyLimitMinutes * 60
	}
	if params.IntervalMinutes >= 5 && params.IntervalMinutes <= 240 {
		s.cfg.IntervalDurationSeconds = params.IntervalMinutes * 60
	}
	if params.CooldownMinutes >= 15 && params.CooldownMinutes <= 1440 {
		s.cfg.CooldownGapSeconds = params.CooldownMinutes * 60
	}
	if params.AutoPauseMinutes >= 1 && params.AutoPauseMinutes <= 120 {
		s.cfg.AutoPauseIdleSeconds = params.AutoPauseMinutes * 60
	}
	s.cfg.Filter = params.Filter
	if params.Sites != nil {
		cleanSites := *params.Sites
		cleanSites.CustomBlockedDomains = blocker.SanitizeCustomDomains(cleanSites.CustomBlockedDomains)
		s.cfg.Sites = cleanSites
	}
	s.compiled = matcher.Compile(s.cfg.Filter)

	s.advanceLocked(now)
	if err := s.persistConfigLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	if err := s.persistStateLocked(); err != nil {
		return StatusSnapshot{}, err
	}
	return s.snapshotLocked(now), nil
}

func hasNewTopicsOrChannels(oldF, newF topics.FilterSettings) bool {
	oldTopics := make(map[string]bool, len(oldF.CustomTopics))
	for _, t := range oldF.CustomTopics {
		if t.Enabled {
			oldTopics[matcher.NormalizeText(t.Label)] = true
		}
	}
	for _, t := range newF.CustomTopics {
		if t.Enabled && !oldTopics[matcher.NormalizeText(t.Label)] {
			return true
		}
	}
	oldCh := make(map[string]bool, len(oldF.TrustedChannels))
	for _, c := range oldF.TrustedChannels {
		if c.Enabled {
			oldCh[matcher.NormalizeChannelName(c.Name)] = true
		}
	}
	for _, c := range newF.TrustedChannels {
		if c.Enabled && !oldCh[matcher.NormalizeChannelName(c.Name)] {
			return true
		}
	}
	return false
}

func removedAnyDomain(oldDomains, newDomains []string) bool {
	present := make(map[string]bool, len(newDomains))
	for _, d := range newDomains {
		present[d] = true
	}
	for _, d := range oldDomains {
		if !present[d] {
			return true
		}
	}
	return false
}

// VerifyUninstallAllowed checks both Master Password AND Commitment Lock!
func (s *Store) VerifyUninstallAllowed(password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFunc()
	s.advanceLocked(now)

	if err := s.verifyPasswordLocked(password, now); err != nil {
		return err
	}
	if s.commitmentRemainingLocked(now) > 0 {
		until := time.Unix(s.st.CommitmentLockedUntilUnix, 0).Local().Format("2006-01-02 15:04")
		return fmt.Errorf("commitment lock active until %s — uninstall is blocked even with Master Password", until)
	}
	return nil
}

// SetInitialPassword sets the master password when none is configured yet.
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

// VerifyMasterPassword checks password (used by CLI).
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

func (s *Store) snapshotLocked(now time.Time) StatusSnapshot {
	actCopy := make([]ActivityEntry, len(s.activity))
	copy(actCopy, s.activity)
	commitRem := s.commitmentRemainingLocked(now)
	commitUntil := ""
	if commitRem > 0 {
		commitUntil = time.Unix(s.st.CommitmentLockedUntilUnix, 0).Local().Format("2006-01-02 15:04")
	}
	return StatusSnapshot{
		Date:                       s.st.Date,
		Mode:                       s.st.Mode,
		FilteringActive:            s.st.Mode != ModeFreeSession,
		TimerTicking:               s.isTimerTickingLocked(now),
		ActiveNonDevTabs:           s.countActiveNonDevTabsLocked(now.Unix()),
		DailyLimitSeconds:          s.cfg.DailyFreeLimitSeconds,
		IntervalDurationSeconds:    s.cfg.IntervalDurationSeconds,
		IntervalUsedSeconds:        s.st.IntervalUsedSeconds,
		IntervalRemainingSeconds:   s.intervalRemainingLocked(),
		CooldownGapSeconds:         s.cfg.CooldownGapSeconds,
		CooldownRemainingSeconds:   s.cooldownRemainingLocked(now),
		ExtraGrantedSeconds:        s.st.ExtraGrantedSeconds,
		TotalBudgetSeconds:         s.totalBudgetLocked(),
		UsedSeconds:                s.st.UsedSeconds,
		RemainingSeconds:           s.remainingLocked(),
		CommitmentLocked:           commitRem > 0,
		CommitmentLockedUntil:      commitUntil,
		CommitmentRemainingSeconds: commitRem,
		AutoPauseIdleSeconds:       s.cfg.AutoPauseIdleSeconds,
		AdsBlockedToday:            s.st.AdsBlockedToday,
		VideosBlockedToday:         s.st.VideosBlockedToday,
		VideosAllowedToday:         s.st.VideosAllowedToday,
		Filter:                     s.cfg.Filter,
		Sites:                      s.cfg.Sites,
		RecentActivity:             actCopy,
		PasswordConfigured:         s.cfg.PasswordHash != "",
		EnforceSystemProxy:         s.cfg.EnforceSystemProxy,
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
