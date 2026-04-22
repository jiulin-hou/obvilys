package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const staleThreshold = 5 * time.Minute

type entry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// Limiter is a per-IP rate limiter with lazy eviction of stale entries.
type Limiter struct {
	mu       sync.Mutex
	limiters map[string]entry
	r        rate.Limit
	burst    int
}

// New creates a Limiter allowing perSecond events with the given burst size.
func New(perSecond float64, burst int) *Limiter {
	return &Limiter{
		limiters: make(map[string]entry),
		r:        rate.Limit(perSecond),
		burst:    burst,
	}
}

// Allow reports whether the given IP's request should be permitted.
func (l *Limiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()

	for k, e := range l.limiters {
		if now.Sub(e.lastSeen) > staleThreshold {
			delete(l.limiters, k)
		}
	}

	e, ok := l.limiters[ip]
	if !ok {
		e = entry{limiter: rate.NewLimiter(l.r, l.burst)}
	}
	e.lastSeen = now
	l.limiters[ip] = e
	return e.limiter.Allow()
}
