package ratelimit

import (
	"testing"
	"time"
)

func TestAllowUnderBurst(t *testing.T) {
	l := New(100, 5) // 100/s, burst 5
	for i := 0; i < 5; i++ {
		if !l.Allow("1.2.3.4") {
			t.Fatalf("request %d should be allowed within burst", i+1)
		}
	}
}

func TestDenyOverBurst(t *testing.T) {
	l := New(1, 1) // 1/s, burst 1
	l.Allow("1.2.3.4") // consume the burst token
	if l.Allow("1.2.3.4") {
		t.Fatal("should be denied after burst exhausted")
	}
}

func TestDifferentIPsAreIndependent(t *testing.T) {
	l := New(1, 1)
	l.Allow("1.1.1.1") // exhaust burst for IP1
	if !l.Allow("2.2.2.2") {
		t.Fatal("different IP should have its own independent limit")
	}
}

func TestStaleEntryCleanup(t *testing.T) {
	l := New(100, 10)
	l.Allow("1.1.1.1")

	// Manually backdate the lastSeen so it looks stale
	l.mu.Lock()
	e := l.limiters["1.1.1.1"]
	e.lastSeen = time.Now().Add(-10 * time.Minute)
	l.limiters["1.1.1.1"] = e
	l.mu.Unlock()

	// Triggering Allow for another IP runs cleanup
	l.Allow("2.2.2.2")

	l.mu.Lock()
	_, exists := l.limiters["1.1.1.1"]
	l.mu.Unlock()

	if exists {
		t.Fatal("stale entry should have been cleaned up")
	}
}
