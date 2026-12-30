package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pbkdf2Iterations = 600000
	pbkdf2KeyLen     = 32
	saltLen          = 16
	minPasswordLen   = 6
)

// HashPassword derives a salted PBKDF2-HMAC-SHA256 hash encoded as:
// pbkdf2_sha256$<iterations>$<base64_salt>$<base64_hash>
func HashPassword(password string) (string, error) {
	if len(password) < minPasswordLen {
		return "", fmt.Errorf("password must be at least %d characters", minPasswordLen)
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, pbkdf2KeyLen)
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// VerifyPassword checks password against an encoded PBKDF2 hash in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 10000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, iters, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// RateLimiter prevents rapid password guessing against the local API.
type RateLimiter struct {
	mu           sync.Mutex
	failures     int
	lockedUntil  time.Time
	maxFailures  int
	lockDuration time.Duration
}

// NewRateLimiter creates a rate limiter allowing maxFailures before cooling down.
func NewRateLimiter(maxFailures int, lockDuration time.Duration) *RateLimiter {
	return &RateLimiter{
		maxFailures:  maxFailures,
		lockDuration: lockDuration,
	}
}

// ErrLockedOut is returned when too many invalid password attempts occur.
var ErrLockedOut = errors.New("too many failed password attempts")

// CheckAndVerify verifies password while enforcing brute-force lockout.
func (r *RateLimiter) CheckAndVerify(password, encoded string, now time.Time) (bool, time.Duration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if now.Before(r.lockedUntil) {
		return false, r.lockedUntil.Sub(now), ErrLockedOut
	}

	if VerifyPassword(password, encoded) {
		r.failures = 0
		r.lockedUntil = time.Time{}
		return true, 0, nil
	}

	r.failures++
	if r.failures >= r.maxFailures {
		r.lockedUntil = now.Add(r.lockDuration)
		r.failures = 0
		return false, r.lockDuration, ErrLockedOut
	}
	return false, 0, nil
}
