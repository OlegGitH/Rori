package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/OlegGitH/Rori/internal/ratelimit"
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
// API from their own server, so all their users share one address there. A
// token that signed in within the last ten minutes passes an address penalty,
// so a frontend reaching the API from a public address keeps serving its
// signed-in users while expired sessions or a flood spend that address's
// budget.
var (
	tokenFailures   = ratelimit.Policy{Name: "auth-failure-token", Limit: 20, Window: time.Minute}
	addressFailures = ratelimit.Policy{Name: "auth-failure-address", Limit: 300, Window: time.Minute}
)

const recentSignIn = 10 * time.Minute

type failureKey struct {
	key    string
	policy ratelimit.Policy
	// status answers a caller serving this penalty. A token that failed 20
	// times in a minute is invalid, so it keeps getting 401, which clients
	// treat as "sign in again", just without the database lookup. A flooding
	// address gets 429.
	status int
}

func tokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "token:" + hex.EncodeToString(sum[:12])
}

func authFailureKeys(token, address string) []failureKey {
	var keys []failureKey
	if token != "" {
		keys = append(keys, failureKey{tokenKey(token), tokenFailures, http.StatusUnauthorized})
	}
	if addr, err := netip.ParseAddr(address); err == nil && !addr.IsLoopback() && !addr.IsPrivate() && !addr.IsLinkLocalUnicast() && !addr.IsUnspecified() {
		keys = append(keys, failureKey{"address:" + addr.String(), addressFailures, http.StatusTooManyRequests})
	}
	return keys
}

// expiringSet holds keys until a time, in this process: the tokens and
// addresses serving a failure penalty, and the tokens that signed in
// recently. It holds at most expiringEntries keys; a zero value is ready.
type expiringSet struct {
	mu    sync.Mutex
	until map[string]time.Time
}

const expiringEntries = 10000

// active reports whether key is held at now, and for how much longer.
func (e *expiringSet) active(key string, now time.Time) (time.Duration, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	until, ok := e.until[key]
	if !ok {
		return 0, false
	}
	if !now.Before(until) {
		delete(e.until, key)
		return 0, false
	}
	return until.Sub(now), true
}

func (e *expiringSet) add(key string, until, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.until == nil {
		e.until = map[string]time.Time{}
	}
	if _, present := e.until[key]; !present && len(e.until) >= expiringEntries {
		for k, t := range e.until {
			if !now.Before(t) {
				delete(e.until, k)
			}
		}
		if len(e.until) >= expiringEntries {
			return // Full of live keys: the shared limiter still counts.
		}
	}
	e.until[key] = until
}

// refuseFailingCaller answers when this request's token or address is
// serving a penalty, and reports whether it did.
func (s *Server) refuseFailingCaller(w http.ResponseWriter, r *http.Request) bool {
	now := time.Now()
	token := bearerToken(r)
	for _, k := range authFailureKeys(token, s.clientAddress(r)) {
		wait, blocked := s.authPenalty.active(k.key, now)
		if !blocked {
			continue
		}
		if k.status == http.StatusTooManyRequests && token != "" {
			if _, signedIn := s.authRecent.active(tokenKey(token), now); signedIn {
				continue
			}
		}
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Round(time.Second).Seconds()))))
		if k.status == http.StatusUnauthorized {
			write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		} else {
			write(w, http.StatusTooManyRequests, map[string]string{"error": "too many failed sign-ins; try again shortly"})
		}
		return true
	}
	return false
}

// countAuthFailure spends one unit of each failure budget that applies and
// starts a penalty for any budget that is exhausted. It reports whether one
// was, so the caller can skip recording failures that are being refused.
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

// noteSignIn remembers that the request's token authenticated, so an address
// penalty does not refuse it.
func (s *Server) noteSignIn(r *http.Request) {
	if token := bearerToken(r); token != "" {
		now := time.Now()
		s.authRecent.add(tokenKey(token), now.Add(recentSignIn), now)
	}
}

// authFailureWriters bounds concurrent records of refused sign-ins. When all
// are busy the record is dropped: the failure is still refused and
// counted.
var authFailureWriters = make(chan struct{}, 16)

// noteAuthFailure records a refused authentication without delaying the
// response. The failure budgets bound how fast anyone can fail, and
// authFailureWriters how many records are written at once.
func (s *Server) noteAuthFailure(r *http.Request, token, method, reason string) {
	ip, agent, path := s.clientAddress(r), r.UserAgent(), r.URL.Path
	// Drop the record when every writer is busy.
	select {
	case authFailureWriters <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-authFailureWriters }()
		ctx, cancel := contextWithTimeout(3 * time.Second)
		defer cancel()
		if err := s.Store.RecordAuthFailure(ctx, token, method, ip, agent, path, reason); err != nil && s.Log != nil {
			s.Log.Warn("auth.failure_not_recorded", "error", err)
		}
	}()
}
