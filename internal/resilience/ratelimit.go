package resilience

import (
	"math/rand/v2"
	"strconv"
	"sync"
	"time"
)

type TokenBucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func NewTokenBucket(ratePerSec float64, burst int) *TokenBucket {
	if ratePerSec <= 0 {
		ratePerSec = 1000
	}
	if burst <= 0 {
		burst = 10
	}
	b := float64(burst)
	return &TokenBucket{
		rate:   ratePerSec,
		burst:  b,
		tokens: b,
		last:   time.Now(),
	}
}

func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	if now.After(tb.last) {
		elapsed := now.Sub(tb.last).Seconds()
		tb.tokens += elapsed * tb.rate
		if tb.tokens > tb.burst {
			tb.tokens = tb.burst
		}
		tb.last = now
	}
	if tb.tokens >= 1.0 {
		tb.tokens -= 1.0
		return true
	}
	return false
}

func RetryDelay(attempt int, retryAfterHeader string) time.Duration {
	if retryAfterHeader != "" {
		if secs, err := strconv.Atoi(retryAfterHeader); err == nil && secs > 0 {
			d := time.Duration(secs) * time.Second
			if d > 5*time.Second {
				return 5 * time.Second
			}
			return d
		}
	}
	base := 40 * time.Millisecond
	d := base << min(attempt, 5)
	jitter := time.Duration(rand.IntN(25)) * time.Millisecond
	return d + jitter
}
