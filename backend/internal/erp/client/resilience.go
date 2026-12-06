package client

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// ErrCircuitOpen is returned without a request while the breaker is open.
var ErrCircuitOpen = errors.New("erp: circuit open, TodayERP is failing")

// Resilience settings for TodayERP calls.
type Resilience struct {
	RatePerSec  float64       // token refill per second; 0 disables limiting
	Burst       int           // bucket size; 0 means 1
	MaxRetries  int           // extra attempts after the first
	BaseBackoff time.Duration // first delay, doubled each attempt
	MaxBackoff  time.Duration
	FailureRun  int           // consecutive failures that open the breaker; 0 disables
	Cooldown    time.Duration // how long it stays open before one probe
}

// DefaultResilience suits the three daily syncs: gentle on the ERP, patient on errors.
func DefaultResilience(ratePerSec float64) Resilience {
	return Resilience{RatePerSec: ratePerSec, Burst: 5, MaxRetries: 4,
		BaseBackoff: 500 * time.Millisecond, MaxBackoff: 30 * time.Second, FailureRun: 8, Cooldown: time.Minute}
}

// Wrap builds breaker -> retry -> rate limit -> inner. The limiter sits inside
// the retry so every attempt costs a token; the breaker sees only final results.
func (r Resilience) Wrap(inner Doer) Doer {
	if inner == nil {
		inner = &http.Client{Timeout: 30 * time.Second}
	}
	d := inner
	if r.RatePerSec > 0 {
		d = &RateLimited{Next: d, Bucket: NewBucket(r.RatePerSec, r.Burst)}
	}
	d = &Retrying{Next: d, Max: r.MaxRetries, Base: r.BaseBackoff, Cap: r.MaxBackoff}
	if r.FailureRun > 0 {
		d = &Breaker{Next: d, Threshold: r.FailureRun, Cooldown: r.Cooldown}
	}
	return d
}

// Bucket is an in-process token bucket.
type Bucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
	now    func() time.Time
}

func NewBucket(ratePerSec float64, burst int) *Bucket {
	if burst < 1 {
		burst = 1
	}
	return &Bucket{rate: ratePerSec, burst: float64(burst), tokens: float64(burst), now: time.Now}
}

// Wait blocks until a token is free or ctx ends.
func (b *Bucket) Wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		now := b.now()
		if !b.last.IsZero() {
			b.tokens = min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
		}
		b.last = now
		if b.tokens >= 1 {
			b.tokens--
			b.mu.Unlock()
			return nil
		}
		wait := time.Duration((1 - b.tokens) / b.rate * float64(time.Second))
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

type RateLimited struct {
	Next   Doer
	Bucket *Bucket
}

func (l *RateLimited) Do(req *http.Request) (*http.Response, error) {
	if err := l.Bucket.Wait(req.Context()); err != nil {
		return nil, err
	}
	return l.Next.Do(req)
}

// Retrying repeats idempotent GETs on network errors, 429 and 5xx, with
// exponential backoff and jitter, and waits for Retry-After when the server sets it.
type Retrying struct {
	Next Doer
	Max  int
	Base time.Duration
	Cap  time.Duration
	// Sleep is replaced in tests.
	Sleep func(ctx context.Context, d time.Duration) error
}

func retryable(status int) bool { return status == http.StatusTooManyRequests || status >= 500 }

func (r *Retrying) Do(req *http.Request) (*http.Response, error) {
	var lastErr error
	for attempt := 0; ; attempt++ {
		res, err := r.Next.Do(req)
		var wait time.Duration
		switch {
		case err != nil:
			if req.Context().Err() != nil {
				return nil, err
			}
			lastErr = err
		case retryable(res.StatusCode):
			wait = retryAfter(res)
			lastErr = errors.New("status " + strconv.Itoa(res.StatusCode))
			if attempt >= r.Max { // hand the final response to the caller
				return res, nil
			}
			io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16)) //nolint:errcheck
			res.Body.Close()
		default:
			return res, nil
		}
		if attempt >= r.Max {
			return nil, lastErr
		}
		if wait <= 0 {
			wait = r.backoff(attempt)
		}
		if err := r.sleep(req.Context(), wait); err != nil {
			return nil, err
		}
	}
}

// backoff is Base*2^attempt capped at Cap, with equal jitter.
func (r *Retrying) backoff(attempt int) time.Duration {
	base := r.Base
	if base <= 0 {
		base = 500 * time.Millisecond
	}
	d := base << min(attempt, 20)
	if r.Cap > 0 && d > r.Cap {
		d = r.Cap
	}
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

func (r *Retrying) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryAfter reads seconds or an HTTP date; 0 when absent or invalid.
func retryAfter(res *http.Response) time.Duration {
	v := res.Header.Get("Retry-After")
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, time.Until(t))
	}
	return 0
}

// Breaker opens after Threshold consecutive failures (network errors and 5xx).
// After Cooldown one probe is let through; success closes it again.
type Breaker struct {
	Next      Doer
	Threshold int
	Cooldown  time.Duration

	mu       sync.Mutex
	failures int
	openedAt time.Time
	probing  bool
	now      func() time.Time
}

func (b *Breaker) clock() time.Time {
	if b.now != nil {
		return b.now()
	}
	return time.Now()
}

func (b *Breaker) Do(req *http.Request) (*http.Response, error) {
	b.mu.Lock()
	if b.failures >= b.Threshold {
		if b.clock().Sub(b.openedAt) < b.Cooldown || b.probing {
			b.mu.Unlock()
			return nil, ErrCircuitOpen
		}
		b.probing = true
	}
	b.mu.Unlock()

	res, err := b.Next.Do(req)
	failed := err != nil && req.Context().Err() == nil || err == nil && res.StatusCode >= 500

	b.mu.Lock()
	defer b.mu.Unlock()
	b.probing = false
	if failed {
		b.failures++
		if b.failures >= b.Threshold {
			b.openedAt = b.clock()
		}
	} else if err == nil {
		b.failures = 0
	}
	return res, err
}
