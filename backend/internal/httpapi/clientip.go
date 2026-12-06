package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// maxForwardedHops bounds the work done on one X-Forwarded-For header.
const maxForwardedHops = 20

type clientAddrKey struct{}

// trustedProxies are the reverse proxies whose X-Forwarded-For is believed.
type trustedProxies []netip.Prefix

func (t trustedProxies) contains(addr netip.Addr) bool {
	return slices.ContainsFunc(t, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// clientAddr returns the address of the caller. It is the connection's address
// unless that is a trusted proxy. Then X-Forwarded-For is read from the right,
// where proxies append, up to the first address that is not a trusted proxy;
// anything further left was supplied by that caller and could be forged. The
// result is the zero Addr if the connection's address cannot be parsed.
func (t trustedProxies) clientAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	client, ok := parseAddr(host)
	if !ok || !t.contains(client) {
		return client
	}

	// A proxy may add a second header line instead of extending the first.
	rest := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	for hops := 0; rest != "" && hops < maxForwardedHops; hops++ {
		comma := strings.LastIndexByte(rest, ',')
		addr, ok := parseAddr(rest[comma+1:])
		if !ok {
			break // nothing beyond a malformed entry can be relied on
		}
		client = addr
		if !t.contains(client) {
			break
		}
		rest = rest[:max(comma, 0)]
	}
	return client
}

// parseAddr reads an IP address, optionally with a port, in canonical form.
func parseAddr(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	addr, err := netip.ParseAddr(s)
	if err != nil {
		withPort, portErr := netip.ParseAddrPort(s)
		if portErr != nil {
			return netip.Addr{}, false
		}
		addr = withPort.Addr()
	}
	return addr.Unmap().WithZone(""), true
}

// resolveClient stores the caller's address for later handlers and the logger.
func resolveClient(proxies trustedProxies) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), clientAddrKey{}, proxies.clientAddr(r))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// clientFrom returns the address stored by resolveClient.
func clientFrom(ctx context.Context) netip.Addr {
	addr, _ := ctx.Value(clientAddrKey{}).(netip.Addr)
	return addr
}
