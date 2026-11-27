package api

import (
	"sync"
	"time"
)

// rateLimiter is a fixed-window counter keyed by vehicle id.
//
// Location updates arrive per vehicle, so the limit is per vehicle rather
// than per client IP: one badly behaved telematics box should not be able to
// exhaust the budget for the rest of the fleet. A fixed window is enough
// here — the goal is to bound write amplification, not to shape traffic
// precisely — and it costs one map lookup per request.
type rateLimiter struct {
	mu      sync.Mutex
	counts  map[string]*window
	limit   int
	size    time.Duration
	done    chan struct{}
	stopper sync.Once
}

type window struct {
	count int
	start time.Time
}

// newRateLimiter returns a limiter allowing limit events per window per key.
// A limit of zero disables limiting.
func newRateLimiter(limit int, size time.Duration) *rateLimiter {
	rl := &rateLimiter{
		counts: make(map[string]*window),
		limit:  limit,
		size:   size,
		done:   make(chan struct{}),
	}

	if limit > 0 {
		go rl.reap()
	}
	return rl
}

// allow reports whether the key may proceed, and how long until the current
// window resets when it may not.
func (rl *rateLimiter) allow(key string) (bool, time.Duration) {
	if rl.limit <= 0 {
		return true, 0
	}

	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	w, ok := rl.counts[key]
	if !ok || now.Sub(w.start) >= rl.size {
		rl.counts[key] = &window{count: 1, start: now}
		return true, 0
	}

	if w.count >= rl.limit {
		return false, rl.size - now.Sub(w.start)
	}

	w.count++
	return true, 0
}

// reap drops windows that have expired so the map does not grow with the
// fleet over the life of the process.
func (rl *rateLimiter) reap() {
	ticker := time.NewTicker(rl.size)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			cutoff := time.Now().Add(-2 * rl.size)
			rl.mu.Lock()
			for key, w := range rl.counts {
				if w.start.Before(cutoff) {
					delete(rl.counts, key)
				}
			}
			rl.mu.Unlock()

		case <-rl.done:
			return
		}
	}
}

func (rl *rateLimiter) stop() {
	rl.stopper.Do(func() { close(rl.done) })
}
