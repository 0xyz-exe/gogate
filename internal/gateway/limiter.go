package gateway

import (
	"sync"
	"time"
)

type bucket struct {
	tokens        float64
	updated, seen time.Time
}
type limiter struct {
	mu          sync.Mutex
	entries     map[string]bucket
	rate, burst float64
	max         int
	ttl         time.Duration
}

func newLimiter(rate, burst float64, max int, ttl time.Duration) *limiter {
	return &limiter{entries: make(map[string]bucket), rate: rate, burst: burst, max: max, ttl: ttl}
}
func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= l.max {
			l.evict(now)
		}
		if len(l.entries) >= l.max {
			return false
		}
		b = bucket{tokens: l.burst, updated: now}
	}
	elapsed := now.Sub(b.updated).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
	}
	b.updated = now
	b.seen = now
	if b.tokens < 1 {
		l.entries[key] = b
		return false
	}
	b.tokens--
	l.entries[key] = b
	return true
}
func (l *limiter) evict(now time.Time) {
	for k, b := range l.entries {
		if now.Sub(b.seen) >= l.ttl {
			delete(l.entries, k)
		}
	}
}
func (l *limiter) sweep(now time.Time) { l.mu.Lock(); defer l.mu.Unlock(); l.evict(now) }
