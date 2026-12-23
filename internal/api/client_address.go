package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientAddress is the caller's network address. Forwarded headers are
// trusted only when the operator says a proxy sets them (TrustedProxies);
// otherwise anyone could choose the address recorded against them.
func (s *Server) clientAddress(r *http.Request) string {
	return forwardedClientAddress(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), s.TrustedProxies)
}

// forwardedClientAddress walks only the explicitly trusted suffix of a proxy chain.
// A direct client can never choose its address through a forwarded header.
func forwardedClientAddress(remote, forwarded string, trusted []netip.Prefix) string {
	host, _, e := net.SplitHostPort(remote)
	if e != nil {
		host = remote
	}
	addr, e := netip.ParseAddr(host)
	if e != nil {
		return ""
	}
	addr = addr.Unmap()
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	if !isTrusted(addr) {
		return addr.String()
	}
	parts := strings.Split(forwarded, ",")
	if len(parts) > 16 {
		return addr.String()
	}
	for i := len(parts) - 1; i >= 0; i-- {
		next, e := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if e != nil {
			return addr.String()
		}
		addr = next.Unmap()
		if !isTrusted(addr) {
			return addr.String()
		}
	}
	return addr.String()
}

// ParseTrustedProxies reads the comma-separated CIDR list of proxies whose
// X-Forwarded-For header may name the client.
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	out := []netip.Prefix{}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	for _, v := range strings.Split(raw, ",") {
		p, e := netip.ParsePrefix(strings.TrimSpace(v))
		if e != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR")
		}
		out = append(out, p.Masked())
	}
	return out, nil
}
