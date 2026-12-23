package egress

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

// Options are trusted construction inputs, never request-provided authority.
// LocalEndpoints is restricted to exact loopback or named local-service origins
// for development/tests. Production startup rejects all such exceptions.
type Options struct {
	LocalEndpoints []string
	Resolver       Resolver
}

type originKey struct{}

var localServiceName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

func canonicalOrigin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func validateRequest(r *http.Request) error {
	if r == nil || r.URL == nil || (r.URL.Scheme != "http" && r.URL.Scheme != "https") || r.URL.Hostname() == "" || r.URL.User != nil || strings.Contains(r.URL.Hostname(), "%") {
		return &BlockedError{Reason: "unsupported target URL"}
	}
	if port := r.URL.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return &BlockedError{Host: r.URL.Hostname(), Reason: "invalid target port"}
		}
	}
	return nil
}

func ValidateLocalEndpoints(endpoints []string) error {
	for _, raw := range endpoints {
		u, err := url.Parse(raw)
		if err != nil || validateRequest(&http.Request{URL: u}) != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return fmt.Errorf("local egress exceptions must be exact HTTP(S) test origins")
		}
		ip, err := netip.ParseAddr(u.Hostname())
		if (err == nil && !ip.Unmap().IsLoopback()) || (err != nil && !localServiceName.MatchString(strings.ToLower(u.Hostname()))) {
			return fmt.Errorf("local egress exceptions require a loopback IP or an unqualified local service name")
		}
	}
	return nil
}

func withOrigin(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), originKey{}, canonicalOrigin(r.URL)))
}

func protectedTransport(base http.RoundTripper, options Options) (http.RoundTripper, error) {
	if err := ValidateLocalEndpoints(options.LocalEndpoints); err != nil {
		return nil, &BlockedError{Reason: err.Error()}
	}
	if base == nil {
		base = http.DefaultTransport
	}
	native, ok := base.(*http.Transport)
	if !ok || native.DialTLSContext != nil || native.DialTLS != nil {
		return nil, &BlockedError{Reason: "transport cannot enforce destination pinning"}
	}
	cloned := native.Clone()
	dial := cloned.DialContext
	if dial == nil {
		dial = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	}
	resolver := options.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	local := map[string]bool{}
	for _, raw := range options.LocalEndpoints {
		u, _ := url.Parse(raw)
		_, parseErr := netip.ParseAddr(u.Hostname())
		local[canonicalOrigin(u)] = parseErr != nil && !strings.EqualFold(u.Hostname(), "localhost")
	}
	// A proxy or a TLS dial override could resolve the destination a second
	// time, bypassing the address selected by this guard.
	cloned.Proxy = nil
	cloned.Dial = nil
	cloned.DialContext = (&addressGuard{resolver: resolver, dial: dial, local: local}).DialContext
	return cloned, nil
}

type addressGuard struct {
	resolver Resolver
	dial     func(context.Context, string, string) (net.Conn, error)
	local    map[string]bool
}

func (g *addressGuard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, &BlockedError{Host: host, Reason: "invalid dial target"}
	}
	origin, _ := ctx.Value(originKey{}).(string)
	privateService, configured := g.local[origin]
	allowLocal := configured && strings.HasSuffix(origin, "://"+net.JoinHostPort(strings.ToLower(host), port))
	addresses, err := g.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, &BlockedError{Host: host, Reason: "DNS returned no addresses"}
	}
	for _, address := range addresses {
		ip := address.Unmap()
		if !publicAddress(ip) && !(allowLocal && ip.Zone() == "" && (ip.IsLoopback() || (privateService && ip.IsPrivate()))) {
			return nil, &BlockedError{Host: host, Reason: "private or reserved destination"}
		}
	}
	var last error
	for _, ip := range addresses {
		// Dial the checked IP, never the hostname. This prevents a second
		// DNS answer from rebinding the connection to a private address.
		connection, err := g.dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return connection, nil
		}
		last = err
	}
	return nil, last
}

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func publicAddress(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, reserved := range specialNetworks {
		if reserved.Contains(ip) {
			return false
		}
	}
	return true
}
