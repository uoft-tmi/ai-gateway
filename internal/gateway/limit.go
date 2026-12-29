package gateway

import (
	"context"
	"sync"
	"time"
)

// Limiter decides whether a caller may send another request now.
type Limiter interface {
	// Allow counts one request for keyID. If the caller is over the limit, wait
	// is how long until the next request would be allowed.
	Allow(ctx context.Context, keyID string) (ok bool, wait time.Duration, err error)
}

// MemoryLimiter is a token bucket per key, held in memory. A full bucket holds
// one minute's requests, so an idle caller can send that many at once. Limits
// are per gateway instance and reset when it restarts.
type MemoryLimiter struct {
	capacity float64
	perToken time.Duration
	now      func() time.Time

	mu      sync.Mutex
	buckets map[string]bucket // one per known key ID, so it can't grow freely
}

type bucket struct {
	tokens  float64
	updated time.Time
}

// NewMemoryLimiter allows perMinute requests per minute for each key.
// perMinute must be at least 1.
func NewMemoryLimiter(perMinute int) *MemoryLimiter {
	return &MemoryLimiter{
		capacity: float64(perMinute),
		perToken: time.Minute / time.Duration(perMinute),
		now:      time.Now,
		buckets:  map[string]bucket{},
	}
}

// Allow implements Limiter.
func (l *MemoryLimiter) Allow(_ context.Context, keyID string) (bool, time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, seen := l.buckets[keyID]
	if !seen {
		b = bucket{tokens: l.capacity, updated: now}
	}
	b.tokens = min(l.capacity, b.tokens+float64(now.Sub(b.updated))/float64(l.perToken))
	b.updated = now

	ok := b.tokens >= 1
	var wait time.Duration
	if ok {
		b.tokens--
	} else {
		wait = time.Duration((1 - b.tokens) * float64(l.perToken))
	}
	l.buckets[keyID] = b
	return ok, wait, nil
}
