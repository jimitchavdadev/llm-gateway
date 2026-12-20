package resilience

import (
	"testing"
	"time"
)

func TestTokenBucketAndCircuitBreakerLifecycle(t *testing.T) {
	tb := NewTokenBucket(10, 2)
	if !tb.Allow() || !tb.Allow() {
		t.Fatal("expected initial burst of 2 to succeed")
	}
	if tb.Allow() {
		t.Fatal("expected 3rd immediate call to be rate-limited")
	}
	time.Sleep(120 * time.Millisecond)
	if !tb.Allow() {
		t.Fatal("expected token refill after 120ms")
	}

	cb := NewCircuitBreaker(2, 80*time.Millisecond)
	if cb.State() != StateClosed || !cb.Allow() {
		t.Fatal("expected initial closed state")
	}
	cb.RecordFailure()
	cb.RecordFailure()
	if cb.State() != StateOpen || cb.Allow() {
		t.Fatal("expected breaker open after 2 failures")
	}
	time.Sleep(95 * time.Millisecond)
	if cb.State() != StateHalfOpen || !cb.Allow() {
		t.Fatal("expected half-open after cooldown")
	}
	cb.RecordSuccess()
	if cb.State() != StateClosed {
		t.Fatal("expected closed after half-open success")
	}
}
