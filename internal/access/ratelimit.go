package access

import (
	"sync"
	"time"
)

// RateLimitConfig tunes brute-force protection for password and TOTP login.
// IP and account dimensions are tracked separately so credential stuffing from
// hostile IPs throttles those IPs heavily without permanently locking out the
// sole administrator account from a legitimate network.
type RateLimitConfig struct {
	IPFreeFailures      int
	IPBaseBackoff       time.Duration
	IPMaxBackoff        time.Duration
	AccountFreeFailures int
	AccountBaseBackoff  time.Duration
	AccountMaxBackoff   time.Duration
	EntryTTL            time.Duration
}

func defaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		IPFreeFailures:      5,
		IPBaseBackoff:       2 * time.Second,
		IPMaxBackoff:        15 * time.Minute,
		AccountFreeFailures: 5,
		AccountBaseBackoff:  1 * time.Second,
		AccountMaxBackoff:   15 * time.Second,
		EntryTTL:            30 * time.Minute,
	}
}

type throttleBucket struct {
	failures     int
	blockedUntil time.Time
	lastSeen     time.Time
}

// LoginRateLimiter enforces progressive per-IP and bounded per-account backoff
// to mitigate credential stuffing without enabling denial-of-service lockouts.
type LoginRateLimiter struct {
	mu      sync.Mutex
	cfg     RateLimitConfig
	byIP    map[string]*throttleBucket
	byUser  map[string]*throttleBucket
	lastGC  time.Time
	gcEvery time.Duration
}

// NewLoginRateLimiter constructs a LoginRateLimiter with normalized defaults.
func NewLoginRateLimiter(cfg RateLimitConfig) *LoginRateLimiter {
	def := defaultRateLimitConfig()
	if cfg.IPFreeFailures <= 0 {
		cfg.IPFreeFailures = def.IPFreeFailures
	}
	if cfg.IPBaseBackoff <= 0 {
		cfg.IPBaseBackoff = def.IPBaseBackoff
	}
	if cfg.IPMaxBackoff <= 0 {
		cfg.IPMaxBackoff = def.IPMaxBackoff
	}
	if cfg.AccountFreeFailures <= 0 {
		cfg.AccountFreeFailures = def.AccountFreeFailures
	}
	if cfg.AccountBaseBackoff <= 0 {
		cfg.AccountBaseBackoff = def.AccountBaseBackoff
	}
	if cfg.AccountMaxBackoff <= 0 {
		cfg.AccountMaxBackoff = def.AccountMaxBackoff
	}
	if cfg.EntryTTL <= 0 {
		cfg.EntryTTL = def.EntryTTL
	}
	return &LoginRateLimiter{
		cfg:     cfg,
		byIP:    make(map[string]*throttleBucket),
		byUser:  make(map[string]*throttleBucket),
		gcEvery: 5 * time.Minute,
	}
}

// Allow reports whether a login attempt from ip for normalizedUsername may proceed.
// When denied, retryAfter indicates how long the caller should wait before retrying.
func (l *LoginRateLimiter) Allow(now time.Time, ip, normalizedUsername string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.maybeCleanupLocked(now)

	var retryAfter time.Duration
	if ip != "" {
		if b, ok := l.byIP[ip]; ok && now.Before(b.blockedUntil) {
			if rem := b.blockedUntil.Sub(now); rem > retryAfter {
				retryAfter = rem
			}
		}
	}
	if normalizedUsername != "" {
		if b, ok := l.byUser[normalizedUsername]; ok && now.Before(b.blockedUntil) {
			if rem := b.blockedUntil.Sub(now); rem > retryAfter {
				retryAfter = rem
			}
		}
	}
	return retryAfter == 0, retryAfter
}

// RecordFailure records a failed authentication attempt and escalates backoff
// independently for the source IP and the targeted account.
func (l *LoginRateLimiter) RecordFailure(now time.Time, ip, normalizedUsername string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.maybeCleanupLocked(now)

	if ip != "" {
		l.recordBucketLocked(l.byIP, ip, now, l.cfg.IPFreeFailures, l.cfg.IPBaseBackoff, l.cfg.IPMaxBackoff)
	}
	if normalizedUsername != "" {
		l.recordBucketLocked(l.byUser, normalizedUsername, now, l.cfg.AccountFreeFailures, l.cfg.AccountBaseBackoff, l.cfg.AccountMaxBackoff)
	}
}

// Reset clears failure history after a successful authentication.
func (l *LoginRateLimiter) Reset(ip, normalizedUsername string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if ip != "" {
		delete(l.byIP, ip)
	}
	if normalizedUsername != "" {
		delete(l.byUser, normalizedUsername)
	}
}

func (l *LoginRateLimiter) recordBucketLocked(
	buckets map[string]*throttleBucket,
	key string,
	now time.Time,
	freeFailures int,
	baseBackoff time.Duration,
	maxBackoff time.Duration,
) {
	b, ok := buckets[key]
	if !ok || now.Sub(b.lastSeen) > l.cfg.EntryTTL {
		b = &throttleBucket{}
		buckets[key] = b
	}
	b.failures++
	b.lastSeen = now

	if b.failures > freeFailures {
		shift := min(b.failures-freeFailures-1, 16)
		backoff := min(baseBackoff<<shift, maxBackoff)
		b.blockedUntil = now.Add(backoff)
	}
}

func (l *LoginRateLimiter) maybeCleanupLocked(now time.Time) {
	if !l.lastGC.IsZero() && now.Sub(l.lastGC) < l.gcEvery {
		return
	}
	l.lastGC = now
	for k, b := range l.byIP {
		if now.Sub(b.lastSeen) > l.cfg.EntryTTL && !now.Before(b.blockedUntil) {
			delete(l.byIP, k)
		}
	}
	for k, b := range l.byUser {
		if now.Sub(b.lastSeen) > l.cfg.EntryTTL && !now.Before(b.blockedUntil) {
			delete(l.byUser, k)
		}
	}
}
