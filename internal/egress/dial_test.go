package egress

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

type resolverFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return f(ctx, network, host)
}

func TestDialPinsTheCheckedIPWithoutResolvingAgain(t *testing.T) {
	lookups := 0
	g := addressGuard{resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		lookups++
		if lookups > 1 {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}), dial: func(_ context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || address != "8.8.8.8:443" {
			t.Fatalf("unchecked dial target %q %q", network, address)
		}
		client, peer := net.Pipe()
		_ = peer.Close()
		return client, nil
	}}
	c, err := g.DialContext(t.Context(), "tcp", "rebind.example:443")
	if err != nil || lookups != 1 {
		t.Fatal("DNS was resolved again", lookups, err)
	}
	_ = c.Close()
}

func TestDialRejectsMixedOrPrivateDNSBeforeConnecting(t *testing.T) {
	for _, target := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.100.100.200", "::1", "::ffff:127.0.0.1", "fd00:ec2::254", "fe80::1", "0.0.0.0", "224.0.0.1", "198.18.0.1", "2001:db8::1", "64:ff9b::a00:1"} {
		t.Run(target, func(t *testing.T) {
			g := addressGuard{resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr(target)}, nil
			}), dial: func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("a private/mixed DNS response reached a dialer")
				return nil, nil
			}}
			if _, err := g.DialContext(t.Context(), "tcp", "mixed.example:443"); !errors.Is(err, ErrBlocked) {
				t.Fatal("private destination was not blocked", err)
			}
		})
	}
}

func TestExplicitLocalOriginIsExactAndTLSIsPreserved(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "verified") }))
	defer server.Close()
	client := Client(server.Client(), allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{server.URL}})
	r, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if _, err = Client(server.Client(), allowOnly("127.0.0.1")).Get(server.URL); !errors.Is(err, ErrBlocked) {
		t.Fatal("loopback allowed without explicit configuration", err)
	}
	wrongScheme := strings.Replace(server.URL, "https:", "http:", 1)
	if _, err = Client(server.Client(), allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{wrongScheme}}).Get(server.URL); !errors.Is(err, ErrBlocked) {
		t.Fatal("a different origin inherited local authority", err)
	}
}

func TestProxyCannotResolveOrRerouteTheCheckedDestination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "direct") }))
	defer server.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("proxy bypassed destination pinning") }))
	defer proxy.Close()
	proxyURL, _ := url.Parse(proxy.URL)
	target, _ := url.Parse(server.URL)
	dialed := ""
	base := &http.Transport{Proxy: http.ProxyURL(proxyURL), DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		dialed = address
		return (&net.Dialer{}).DialContext(ctx, network, target.Host)
	}}
	client := Client(&http.Client{Transport: base}, allowOnly("public.example"), Options{Resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	})})
	r, err := client.Get("http://public.example:" + target.Port())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if string(body) != "direct" || dialed != "8.8.8.8:"+target.Port() || base.Proxy == nil {
		t.Fatal("proxy or original transport was used/modified", dialed)
	}
}

func TestDialCancellationAndTransientDNSRemainDistinctFromPolicyDenial(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	g := addressGuard{resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		t.Fatal("lookup after cancellation")
		return nil, nil
	})}
	if _, err := g.DialContext(ctx, "tcp", "example.com:443"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	failure := &net.DNSError{Err: "temporary lookup failure", IsTemporary: true}
	g.resolver = resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) { return nil, failure })
	if _, err := g.DialContext(t.Context(), "tcp", "example.com:443"); !errors.Is(err, failure) || errors.Is(err, ErrBlocked) {
		t.Fatal("infrastructure failure was mislabeled as policy denial", err)
	}
}

func TestLocalExceptionsAndUnsupportedTransportsFailClosed(t *testing.T) {
	for _, value := range []string{"https://example.com", "http://10.0.0.1", "http://localhost/path", "http://user:password@localhost", "http://localhost:0", "file:///private", "http://localhost?query=1"} {
		if ValidateLocalEndpoints([]string{value}) == nil {
			t.Fatal("invalid local exception accepted", value)
		}
	}
	base := &http.Transport{DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("TLS dial override executed")
		return nil, nil
	}}
	request, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if _, err := Client(&http.Client{Transport: base}, allowOnly("example.com")).Do(request); !errors.Is(err, ErrBlocked) {
		t.Fatal("unverifiable TLS transport accepted", err)
	}
}

func TestNamedLocalServiceExceptionDoesNotGrantMetadataOrOtherOrigins(t *testing.T) {
	for _, test := range []struct {
		name, origin, target, ip string
		allowed                  bool
	}{
		{"named private service", "http://mock-openai:8090", "mock-openai:8090", "172.18.0.5", true},
		{"metadata remains denied", "http://mock-openai:8090", "mock-openai:8090", "169.254.169.254", false},
		{"other port", "http://mock-openai:8091", "mock-openai:8091", "172.18.0.5", false},
		{"other name", "http://other-service:8090", "other-service:8090", "172.18.0.5", false},
		{"localhost cannot grant private subnet", "http://localhost:8090", "localhost:8090", "172.18.0.5", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			dialed := false
			g := addressGuard{
				local: map[string]bool{"http://mock-openai:8090": true, "http://localhost:8090": false},
				resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
					return []netip.Addr{netip.MustParseAddr(test.ip)}, nil
				}),
				dial: func(context.Context, string, string) (net.Conn, error) {
					dialed = true
					client, peer := net.Pipe()
					_ = peer.Close()
					return client, nil
				},
			}
			ctx := context.WithValue(t.Context(), originKey{}, test.origin)
			connection, err := g.DialContext(ctx, "tcp", test.target)
			if connection != nil {
				_ = connection.Close()
			}
			if test.allowed && (err != nil || !dialed) {
				t.Fatalf("configured local service failed: %v", err)
			}
			if !test.allowed && (!errors.Is(err, ErrBlocked) || dialed) {
				t.Fatalf("local exception escaped its boundary: %v, dialed=%v", err, dialed)
			}
		})
	}
}
