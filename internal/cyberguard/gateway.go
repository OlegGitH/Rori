package cyberguard

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ClientAddress walks only the explicitly trusted suffix of a proxy chain.
// A direct client can never choose its address through a forwarded header.
func ClientAddress(remote, forwarded string, trusted []netip.Prefix) string {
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

// Gateway is deliberately an application reverse proxy, not an endpoint EDR or
// an OS firewall. It enforces only signed, unexpired policies for one asset.
type Gateway struct {
	AssetID, PinnedKey string
	Upstream           *url.URL
	TrustedProxies     []netip.Prefix
	Now                func() time.Time
	Admission          Admission
	mu                 sync.Mutex
	Snapshot           EnforcementSnapshot
}

func (g *Gateway) Load(snapshot EnforcementSnapshot) error {
	now := time.Now()
	if g.Now != nil {
		now = g.Now()
	}
	if snapshot.AssetID != g.AssetID || snapshot.IssuedAt.After(now.Add(30*time.Second)) || !snapshot.ValidUntil.After(now) || !g.Admission.Load(snapshot, g.PinnedKey) {
		return fmt.Errorf("invalid, expired or foreign enforcement snapshot")
	}
	g.mu.Lock()
	g.Snapshot = snapshot
	g.mu.Unlock()
	return nil
}
func (g *Gateway) Handler() http.Handler {
	proxy := &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) { p.SetURL(g.Upstream); p.SetXForwarded() }, ErrorHandler: func(w http.ResponseWriter, r *http.Request, e error) {
		http.Error(w, "Protected application unavailable", 502)
	}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		if g.Now != nil {
			now = g.Now()
		}
		address := ClientAddress(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), g.TrustedProxies)
		v := g.Admission.Check(address, now)
		// These headers are gateway-authored evidence, never forwarded from the caller.
		var nonce [16]byte
		_, _ = rand.Read(nonce[:])
		w.Header().Set("X-CyberGuard-Request", hex.EncodeToString(nonce[:]))
		w.Header().Set("X-CyberGuard-Client", address)
		w.Header().Set("Cache-Control", "no-store")
		if v.Status != 200 {
			w.Header().Set("X-CyberGuard-Policy", v.PolicyID)
			w.Header().Set("X-CyberGuard-Hash", v.Hash)
			if v.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(v.RetryAfter))
			}
			http.Error(w, "Request restricted by an approved CyberGuard policy", v.Status)
			return
		}
		if r.URL.Path == "/_cyberguard/probe" {
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			w.WriteHeader(204)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

type ProtocolClient struct {
	Origin, Token string
	HTTP          *http.Client
}

// Transport is implemented separately so the CLI can test with deterministic
// fixture servers and never follows redirects with collector credentials.
