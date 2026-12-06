package httpapi

import (
	"crypto/sha256"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"factiq/internal/ratelimit"
)

const (
	// Every attempt from one client address counts.
	clientAttempts = 20
	clientWindow   = time.Minute

	// Only failed attempts on one account count; a success clears them. This
	// also lets an attacker lock a known account for up to one window.
	accountFailures = 10
	accountWindow   = 15 * time.Minute

	maxTrackedKeys = 10_000
)

// loginGuard slows down password guessing and login floods.
type loginGuard struct {
	byClient  *ratelimit.Limiter
	byAccount *ratelimit.Limiter
}

func newLoginGuard(now func() time.Time) *loginGuard {
	return &loginGuard{
		byClient:  ratelimit.New(clientAttempts, clientWindow, maxTrackedKeys, now),
		byAccount: ratelimit.New(accountFailures, accountWindow, maxTrackedKeys, now),
	}
}

// clientKey is the rate-limit bucket of a caller. IPv6 is grouped by /64, the
// block a single subscriber usually controls. Unknown addresses share a bucket.
func clientKey(addr netip.Addr) string {
	if addr.Is6() {
		if prefix, err := addr.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}

// accountKey is a fixed-size key, so long usernames cannot inflate memory.
func accountKey(username string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(username))))
	return string(sum[:])
}

func setRetryAfter(w http.ResponseWriter, wait time.Duration) {
	seconds := max(1, int(math.Ceil(wait.Seconds())))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
}

func tooManyAttempts(w http.ResponseWriter, wait time.Duration) {
	setRetryAfter(w, wait)
	minutes := max(1, int(math.Ceil(wait.Minutes())))
	writeError(w, http.StatusTooManyRequests,
		"พยายามเข้าสู่ระบบบ่อยเกินไป กรุณาลองใหม่ในอีก "+strconv.Itoa(minutes)+" นาที")
}
