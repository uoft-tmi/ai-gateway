package gateway

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := NewMemoryLimiter(2) // one request every 30 seconds, up to 2 at once
	l.now = func() time.Time { return now }

	for i, step := range []struct {
		advance time.Duration
		key     string
		ok      bool
		wait    time.Duration
	}{
		{0, "a", true, 0},
		{0, "a", true, 0},
		{0, "a", false, 30 * time.Second},
		{0, "b", true, 0}, // callers don't share a limit
		{15 * time.Second, "a", false, 15 * time.Second},
		{15 * time.Second, "a", true, 0},
		{0, "a", false, 30 * time.Second},
		{time.Hour, "a", true, 0}, // idle time never saves up more than 2
		{0, "a", true, 0},
		{0, "a", false, 30 * time.Second},
	} {
		now = now.Add(step.advance)
		ok, wait, err := l.Allow(context.Background(), step.key)
		if ok != step.ok || wait != step.wait || err != nil {
			t.Fatalf("step %d: got %v, %v, %v", i, ok, wait, err)
		}
	}
}

func TestMemoryLimiterConcurrent(t *testing.T) {
	now := time.Unix(0, 0)
	l := NewMemoryLimiter(10)
	l.now = func() time.Time { return now }
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if ok, _, _ := l.Allow(context.Background(), "a"); ok {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("allowed %d requests, want 10", allowed.Load())
	}
}
