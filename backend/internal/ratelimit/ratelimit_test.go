package ratelimit

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestLimiter(limit, maxKeys int) (*Limiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return New(limit, time.Minute, maxKeys, clock.now), clock
}

func mustTake(t *testing.T, l *Limiter, key string, want bool) {
	t.Helper()
	if got, _ := l.Take(key); got != want {
		t.Fatalf("Take(%q) = %v, want %v", key, got, want)
	}
}

func TestLimiter_BlocksAfterLimitUntilWindowResets(t *testing.T) {
	l, clock := newTestLimiter(2, 10)
	mustTake(t, l, "a", true)
	mustTake(t, l, "a", true)

	clock.advance(15 * time.Second)
	ok, retryAfter := l.Take("a")
	if ok || retryAfter != 45*time.Second {
		t.Fatalf("expected blocked for 45s, got ok=%v retryAfter=%v", ok, retryAfter)
	}
	mustTake(t, l, "b", true) // keys are independent

	clock.advance(45 * time.Second)
	mustTake(t, l, "a", true)
}

func TestLimiter_RefundAndReset(t *testing.T) {
	l, _ := newTestLimiter(1, 10)
	mustTake(t, l, "a", true)
	l.Refund("a")
	mustTake(t, l, "a", true)
	mustTake(t, l, "a", false)
	l.Reset("a")
	mustTake(t, l, "a", true)
}

func TestLimiter_StaysBoundedAndKeepsBlockedKeys(t *testing.T) {
	l, clock := newTestLimiter(2, 3)
	mustTake(t, l, "blocked", true)
	mustTake(t, l, "blocked", true)

	for _, key := range []string{"b", "c", "d", "e", "f"} {
		clock.advance(time.Second)
		mustTake(t, l, key, true)
	}
	if len(l.keys) > 3 {
		t.Fatalf("expected at most 3 keys, got %d", len(l.keys))
	}
	mustTake(t, l, "blocked", false)
}
