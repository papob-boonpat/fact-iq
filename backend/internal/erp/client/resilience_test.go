package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeDoer struct {
	calls   int
	respond func(n int) (*http.Response, error)
}

func (f *fakeDoer) Do(*http.Request) (*http.Response, error) {
	f.calls++
	return f.respond(f.calls)
}

func resp(status int, hdr map[string]string) *http.Response {
	r := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return r
}

func req() *http.Request {
	r, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://x/", nil)
	return r
}

func TestRetryHonoursRetryAfterAndStopsOnSuccess(t *testing.T) {
	f := &fakeDoer{respond: func(n int) (*http.Response, error) {
		if n < 3 {
			return resp(429, map[string]string{"Retry-After": "2"}), nil
		}
		return resp(200, nil), nil
	}}
	var waits []time.Duration
	r := &Retrying{Next: f, Max: 4, Base: time.Second, Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	res, err := r.Do(req())
	if err != nil || res.StatusCode != 200 || f.calls != 3 {
		t.Fatalf("res=%v err=%v calls=%d", res, err, f.calls)
	}
	if len(waits) != 2 || waits[0] != 2*time.Second || waits[1] != 2*time.Second {
		t.Fatalf("waits = %v", waits)
	}
}

func TestRetryBackoffGrowsWithJitterAndGivesUp(t *testing.T) {
	f := &fakeDoer{respond: func(int) (*http.Response, error) { return nil, errors.New("boom") }}
	var waits []time.Duration
	r := &Retrying{Next: f, Max: 3, Base: 100 * time.Millisecond, Cap: 250 * time.Millisecond,
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	if _, err := r.Do(req()); err == nil {
		t.Fatal("expected an error")
	}
	if f.calls != 4 || len(waits) != 3 {
		t.Fatalf("calls=%d waits=%v", f.calls, waits)
	}
	for i, w := range waits {
		full := min(100*time.Millisecond<<i, 250*time.Millisecond)
		if w < full/2 || w > full {
			t.Fatalf("wait %d = %v outside [%v, %v]", i, w, full/2, full)
		}
	}
}

func TestRetryDoesNotRepeat4xx(t *testing.T) {
	f := &fakeDoer{respond: func(int) (*http.Response, error) { return resp(404, nil), nil }}
	r := &Retrying{Next: f, Max: 3, Sleep: func(context.Context, time.Duration) error { return nil }}
	res, _ := r.Do(req())
	if res.StatusCode != 404 || f.calls != 1 {
		t.Fatalf("calls=%d", f.calls)
	}
}

func TestBreakerOpensAndProbes(t *testing.T) {
	now := time.Unix(0, 0)
	f := &fakeDoer{respond: func(int) (*http.Response, error) { return resp(503, nil), nil }}
	b := &Breaker{Next: f, Threshold: 2, Cooldown: time.Minute, now: func() time.Time { return now }}
	b.Do(req())
	b.Do(req())
	if _, err := b.Do(req()); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected open circuit, got %v", err)
	}
	if f.calls != 2 {
		t.Fatalf("open breaker must not call through: %d", f.calls)
	}
	now = now.Add(2 * time.Minute)
	f.respond = func(int) (*http.Response, error) { return resp(200, nil), nil }
	if res, err := b.Do(req()); err != nil || res.StatusCode != 200 {
		t.Fatalf("probe failed: %v", err)
	}
	if _, err := b.Do(req()); err != nil {
		t.Fatalf("breaker should have closed: %v", err)
	}
}

func TestBucketLimitsRate(t *testing.T) {
	b := NewBucket(50, 1) // 20 ms per token
	start := time.Now()
	for range 4 {
		if err := b.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 50*time.Millisecond {
		t.Fatalf("4 tokens at 50/s with burst 1 took only %v", el)
	}
}

func TestWrapEndToEnd(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	d := Resilience{RatePerSec: 100, Burst: 2, MaxRetries: 2, BaseBackoff: time.Millisecond}.Wrap(nil)
	r, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	res, err := d.Do(r)
	if err != nil || res.StatusCode != 200 || n != 2 {
		t.Fatalf("res=%v err=%v n=%d", res, err, n)
	}
}
