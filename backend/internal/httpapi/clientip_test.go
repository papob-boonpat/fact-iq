package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestClientAddr(t *testing.T) {
	proxies := trustedProxies{
		netip.MustParsePrefix("10.0.0.2/32"),
		netip.MustParsePrefix("10.0.1.0/24"),
		netip.MustParsePrefix("fd00::/64"),
	}
	const proxy = "10.0.0.2:40000"
	cases := []struct {
		name      string
		remote    string
		forwarded []string // one entry per header line
		want      string
	}{
		{"direct client", "203.0.113.5:1000", nil, "203.0.113.5"},
		{"direct client cannot forge", "203.0.113.5:1000", []string{"9.9.9.9"}, "203.0.113.5"},
		{"proxy without header", proxy, nil, "10.0.0.2"},
		{"through one proxy", proxy, []string{"203.0.113.5"}, "203.0.113.5"},
		{"forged entry on the left", proxy, []string{"9.9.9.9, 203.0.113.5"}, "203.0.113.5"},
		{"forged header line", proxy, []string{"9.9.9.9", "203.0.113.5"}, "203.0.113.5"},
		{"chain of proxies", proxy, []string{"203.0.113.5, 10.0.1.7"}, "203.0.113.5"},
		{"all trusted", proxy, []string{"10.0.1.8, 10.0.1.7"}, "10.0.1.8"},
		{"with port", proxy, []string{"203.0.113.5:5555"}, "203.0.113.5"},
		{"IPv6 with port", proxy, []string{"[2001:db8::1]:5555"}, "2001:db8::1"},
		{"IPv6 proxy", "[fd00::1]:40000", []string{"2001:db8::1"}, "2001:db8::1"},
		{"IPv4-mapped proxy", "[::ffff:10.0.0.2]:40000", []string{"203.0.113.5"}, "203.0.113.5"},
		{"malformed entry", proxy, []string{"203.0.113.5, unknown"}, "10.0.0.2"},
		{"malformed entry behind a proxy", proxy, []string{"9.9.9.9, unknown, 10.0.1.7"}, "10.0.1.7"},
		{"empty entry", proxy, []string{"203.0.113.5,"}, "10.0.0.2"},
		{"hop limit", proxy, []string{"203.0.113.5" + strings.Repeat(", 10.0.1.7", maxForwardedHops)}, "10.0.1.7"},
		{"unparsable connection", "pipe", []string{"203.0.113.5"}, "invalid IP"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = c.remote
			for _, line := range c.forwarded {
				req.Header.Add("X-Forwarded-For", line)
			}
			if got := proxies.clientAddr(req).String(); got != c.want {
				t.Errorf("clientAddr = %s, want %s", got, c.want)
			}
		})
	}
}

func TestClientKey(t *testing.T) {
	key := func(addr string) string { return clientKey(netip.MustParseAddr(addr)) }
	if key("2001:db8::1") != key("2001:db8::ffff") {
		t.Error("addresses in one /64 should share a bucket")
	}
	if key("2001:db8::1") == key("2001:db8:0:1::1") {
		t.Error("different /64 blocks should not share a bucket")
	}
	if key("203.0.113.5") == key("203.0.113.6") {
		t.Error("IPv4 addresses should have their own bucket")
	}
}
