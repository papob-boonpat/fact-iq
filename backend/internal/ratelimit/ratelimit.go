// Package ratelimit implements an in-memory fixed-window limiter.
//
// State is per process: with several API instances, each enforces its own limit.
package ratelimit

import (
	"sync"
	"time"
)

type window struct {
	count   int
	resetAt time.Time
}

// Limiter allows a number of events per key in each time window. It holds at
// most maxKeys keys and is safe for concurrent use.
type Limiter struct {
	limit   int
	period  time.Duration
	maxKeys int
	now     func() time.Time

	mu   sync.Mutex
	keys map[string]window
}

// New returns a limiter allowing limit events per key every period. now is the
// clock, normally time.Now. limit and maxKeys must be positive.
func New(limit int, period time.Duration, maxKeys int, now func() time.Time) *Limiter {
	return &Limiter{
		limit:   limit,
		period:  period,
		maxKeys: maxKeys,
		now:     now,
		keys:    make(map[string]window),
	}
}

// Take records one event for key. When the key has used up its limit it records
// nothing and returns false with the time left until the window resets.
func (l *Limiter) Take(key string) (allowed bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	w, ok := l.keys[key]
	switch {
	case !ok:
		if len(l.keys) >= l.maxKeys {
			l.makeRoom(now)
		}
		w = window{resetAt: now.Add(l.period)}
	case !now.Before(w.resetAt):
		w = window{resetAt: now.Add(l.period)}
	}
	if w.count >= l.limit {
		return false, w.resetAt.Sub(now)
	}
	w.count++
	l.keys[key] = w
	return true, 0
}

// Refund gives back one event previously taken for key.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if w, ok := l.keys[key]; ok && w.count > 0 {
		w.count--
		l.keys[key] = w
	}
}

// Reset forgets key.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.keys, key)
}

// makeRoom drops expired keys. If none had expired it evicts the key closest to
// expiry, preferring keys that are not currently blocked so that flooding with
// new keys does not lift an existing block. The caller holds l.mu.
func (l *Limiter) makeRoom(now time.Time) {
	var victim string
	var victimWindow window
	found := false

	for key, w := range l.keys {
		if !now.Before(w.resetAt) {
			delete(l.keys, key)
			continue
		}
		if !found || l.evictBefore(w, victimWindow) {
			victim, victimWindow, found = key, w, true
		}
	}
	if found && len(l.keys) >= l.maxKeys {
		delete(l.keys, victim)
	}
}

func (l *Limiter) evictBefore(a, b window) bool {
	aBlocked, bBlocked := a.count >= l.limit, b.count >= l.limit
	if aBlocked != bBlocked {
		return bBlocked
	}
	return a.resetAt.Before(b.resetAt)
}
