package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"paro/internal/ratelimit"
)

// Failed sign-ins cost a database lookup each, plus a record of the failure,
// and the request limiter only runs once a caller is authenticated. Without a
// budget, a client looping on a revoked token or a flood of guessed tokens
// would spend the connection pool every tenant shares.
//
// Two budgets apply. Each presented token may fail 20 times a minute, which
// stops a stuck client without touching anyone else. Each public address may
// fail 300 times a minute, which bounds random-token floods. Loopback and
// private addresses get no address budget: the console and the lab call the
// API from their own server, so all their users share one address there, and
// expired sessions must not lock out the valid ones.
var (
	tokenFailures   = ratelimit.Policy{Name: "auth-failure-token", Limit: 20, Window: time.Minute}
	addressFailures = ratelimit.Policy{Name: "auth-failure-address", Limit: 300, Window: time.Minute}
)

type failureKey struct {
	key    string
	policy ratelimit.Policy
	// status answers a caller serving this penalty. A token that failed 20
	// times in a minute is invalid, so it keeps getting 401, which clients
	// treat as "sign in again", just without the database lookup. A flooding
	// address gets 429.
	status int
}

func authFailureKeys(token, address string) []failureKey {
	var keys []failureKey
	if token != "" {
		sum := sha256.Sum256([]byte(token))
		keys = append(keys, failureKey{"token:" + hex.EncodeToString(sum[:12]), tokenFailures, http.StatusUnauthorized})
	}
	if addr, err := netip.ParseAddr(address); err == nil && !addr.IsLoopback() && !addr.IsPrivate() && !addr.IsLinkLocalUnicast() && !addr.IsUnspecified() {
		keys = append(keys, failureKey{"address:" + addr.String(), addressFailures, http.StatusTooManyRequests})
	}
	return keys
}

// penaltyBox remembers, in this process, which tokens and addresses spent
// their failure budget and until when, so their requests are refused before
// any database work. It holds at most penaltyEntries keys.
type penaltyBox struct {
	mu    sync.Mutex
	until map[string]time.Time
}

const penaltyEntries = 10000

func (b *penaltyBox) blocked(key string, now time.Time) (time.Duration, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	until, ok := b.until[key]
	if !ok {
		return 0, false
	}
	if !now.Before(until) {
		delete(b.until, key)
		return 0, false
	}
	return until.Sub(now), true
}

func (b *penaltyBox) add(key string, until, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.until == nil {
		b.until = map[string]time.Time{}
	}
	if len(b.until) >= penaltyEntries {
		for k, t := range b.until {
			if !now.Before(t) {
				delete(b.until, k)
			}
		}
		if len(b.until) >= penaltyEntries {
			return // Full of live penalties: the shared limiter still counts.
		}
	}
	b.until[key] = until
}

// refuseFailingCaller answers when this request's token or address is
// serving a penalty, and reports whether it did.
func (s *Server) refuseFailingCaller(w http.ResponseWriter, r *http.Request) bool {
	now := time.Now()
	for _, k := range authFailureKeys(bearerToken(r), s.clientAddress(r)) {
		if wait, blocked := s.authPenalty.blocked(k.key, now); blocked {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Round(time.Second).Seconds()))))
			if k.status == http.StatusUnauthorized {
				write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			} else {
				write(w, http.StatusTooManyRequests, map[string]string{"error": "too many failed sign-ins; try again shortly"})
			}
			return true
		}
	}
	return false
}

// countAuthFailure spends one unit of each failure budget and starts a
// penalty for any budget that is exhausted. It reports whether one was, so
// the caller can skip recording failures that are already being refused.
// When the limiter is unavailable the failure is not counted: the request is
// refused either way, and an outage must not lock everyone out.
func (s *Server) countAuthFailure(r *http.Request) (exhausted bool) {
	if s.Limiter == nil {
		return false
	}
	now := time.Now()
	for _, k := range authFailureKeys(bearerToken(r), s.clientAddress(r)) {
		result, err := s.Limiter.Allow(r.Context(), k.key, k.policy)
		if err != nil || result.Allowed {
			continue
		}
		s.authPenalty.add(k.key, now.Add(max(time.Second, result.RetryAfter)), now)
		exhausted = true
	}
	return exhausted
}

// authFailureWriters bounds concurrent records of refused sign-ins. When all
// are busy the record is dropped: the failure is still refused and counted.
var authFailureWriters = make(chan struct{}, 16)
