// Package clientip works out which address a request really came from
// when a service sits behind a proxy.
//
// It began as the beacon's (internal/beacon re-exports it under its old
// names) and moved here when the panel needed the same rule (H12): the
// panel's sign-in limits count failures per address, and behind the
// reverse proxy KURULUM section 8 recommends every visitor was
// 127.0.0.1 - one bucket, so thirty wrong passwords from anybody locked
// every owner out. Measured on the live rig before the move.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Resolver works out which address a request really came from.
//
// This matters more here than it looks. The beacon is normally deployed
// behind the site's own web server (nginx or Caddy forwarding /_ca/ to
// it), so http.Request.RemoteAddr is 127.0.0.1 for every visitor on
// earth and the real address only exists in a forwarded header. But
// those headers are just request headers: anyone can set them. Trusting
// them unconditionally would let any client choose its own IP, and
// through it its own country, its own ASN, and its own visitor ID -
// which would not merely corrupt the geography breakdown but poison the
// join back to traffic_snapshots, the one thing running both data
// sources is for.
//
// So headers are read only when the immediate peer is a proxy the
// operator has named. With no configured proxies, RemoteAddr is used
// and forwarded headers are ignored entirely.
type Resolver struct {
	// TrustedProxies are the networks whose forwarded headers are
	// believed. Empty means trust nothing, which is the correct setting
	// when the beacon is exposed directly.
	TrustedProxies []netip.Prefix
}

// ClientIP returns the address to attribute the request to.
func (c Resolver) ClientIP(r *http.Request) (netip.Addr, bool) {
	peer, ok := Peer(r.RemoteAddr)
	if !ok {
		return netip.Addr{}, false
	}
	if !c.Trusts(peer) {
		return peer, true
	}

	// X-Forwarded-For is "client, proxy1, proxy2": appended left to
	// right, so the rightmost entries are the ones added by
	// infrastructure closest to us and the leftmost is whatever the
	// original client claimed. Walking right to left and stopping at
	// the first address we do NOT trust yields the furthest hop that
	// our own trusted chain actually vouched for. Taking the leftmost
	// entry instead - the obvious-looking choice, and a very common bug
	// - would take a value the client itself is free to invent.
	//
	// Every line of the header, not the first: a proxy that adds its own
	// line instead of extending the client's sends two, and they are one
	// list in order (RFC 9110, 5.3). Reading only the first read only the
	// client's (PLAN §X4).
	if forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ","); forwarded != "" {
		hops := strings.Split(forwarded, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			hop, ok := parseHop(hops[i])
			if !ok {
				// A malformed entry breaks the chain of custody: we can
				// no longer tell which side of it is trustworthy, so
				// stop rather than skip past it.
				break
			}
			if !c.Trusts(hop) {
				return hop, true
			}
		}
	}

	// nginx's other convention, and unlike X-Forwarded-For it is a
	// single value with no chain to walk. Sent twice it is not evidence:
	// one of the two is the client's, and nothing says which.
	if lines := r.Header.Values("X-Real-IP"); len(lines) == 1 {
		if real, ok := parseHop(lines[0]); ok {
			return real, true
		}
	}

	// Every hop was itself trusted (or no header was present), so the
	// peer is the best answer available.
	return peer, true
}

// Trusts reports whether ip is inside one of the configured proxy
// networks: whether a forwarding header from that peer is evidence.
func (c Resolver) Trusts(ip netip.Addr) bool {
	for _, prefix := range c.TrustedProxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// Claim is what a request's forwarding headers say, for a log line about
// not believing them, and the header it came from; "" when it has none.
//
// Every line of X-Forwarded-For, as ClientIP reads it: the first line
// alone is the client's own when the proxy added a second.
func Claim(h http.Header) (claim, header string) {
	if lines := h.Values("X-Forwarded-For"); len(lines) > 0 {
		if claim = strings.Join(lines, ", "); claim != "" {
			return claim, "X-Forwarded-For"
		}
	}
	return strings.Join(h.Values("X-Real-IP"), ", "), "X-Real-IP"
}

// Peer parses http.Request.RemoteAddr, which is always host:port for
// TCP listeners.
func Peer(remoteAddr string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		// Not host:port - try it as a bare address, which is what an
		// httptest or unix-socket style caller may produce.
		host = remoteAddr
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}

// parseHop parses one X-Forwarded-For element, tolerating the
// surrounding whitespace the header format allows and the bracketed
// [v6]:port form some proxies emit.
func parseHop(hop string) (netip.Addr, bool) {
	hop = strings.TrimSpace(hop)
	if hop == "" {
		return netip.Addr{}, false
	}
	if ip, err := netip.ParseAddr(hop); err == nil {
		return ip.Unmap(), true
	}
	// Fall back to host:port, which appears when a proxy forwards the
	// source port alongside the address.
	if host, _, err := net.SplitHostPort(hop); err == nil {
		if ip, err := netip.ParseAddr(host); err == nil {
			return ip.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

// ParseTrustedProxies converts configured CIDR strings into prefixes. A
// bare address is accepted and treated as a single-host prefix, since
// "trust 10.0.0.5" is a more natural thing to write in a config than
// "trust 10.0.0.5/32".
func ParseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix.Masked())
			continue
		}
		ip, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, netip.PrefixFrom(ip.Unmap(), ip.Unmap().BitLen()))
	}
	return prefixes, nil
}
