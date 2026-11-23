package cyberguard

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"sync"
	"time"
)

type EnforcementPolicy struct {
	ID             string    `json:"id"`
	AssetID        string    `json:"asset_id"`
	Hash           string    `json:"hash"`
	Action         string    `json:"action"`
	Address        string    `json:"address"`
	LimitPerMinute int       `json:"limit_per_minute"`
	Until          time.Time `json:"until"`
}
type EnforcementSnapshot struct {
	AssetID    string              `json:"asset_id"`
	Policies   []EnforcementPolicy `json:"policies"`
	Generation string              `json:"generation"`
	IssuedAt   time.Time           `json:"issued_at"`
	ValidUntil time.Time           `json:"valid_until"`
	PublicKey  string              `json:"public_key"`
	Signature  string              `json:"signature"`
}

func (s EnforcementSnapshot) SigningContent() any {
	return struct {
		AssetID    string              `json:"asset_id"`
		Policies   []EnforcementPolicy `json:"policies"`
		Generation string              `json:"generation"`
		IssuedAt   time.Time           `json:"issued_at"`
		ValidUntil time.Time           `json:"valid_until"`
	}{s.AssetID, s.Policies, s.Generation, s.IssuedAt, s.ValidUntil}
}
func (s EnforcementSnapshot) Verify(pinned string) bool {
	key, err := base64.RawStdEncoding.DecodeString(pinned)
	if err != nil || len(key) != ed25519.PublicKeySize || s.PublicKey != pinned {
		return false
	}
	signature, err := base64.RawStdEncoding.DecodeString(s.Signature)
	if err != nil {
		return false
	}
	return ed25519.Verify(key, []byte(Digest(s.SigningContent())), signature)
}

type EnforcementReport struct {
	ProposalID     string    `json:"proposal_id"`
	Hash           string    `json:"proposal_hash"`
	Operation      string    `json:"operation"`
	Generation     string    `json:"generation"`
	Outcome        string    `json:"outcome"`
	ClientAddress  string    `json:"client_address"`
	TargetOrigin   string    `json:"target_origin"`
	ObservedAt     time.Time `json:"observed_at"`
	RequestID      string    `json:"request_id"`
	ResponseStatus int       `json:"response_status"`
	Synthetic      bool      `json:"synthetic"`
}
type ReceiptContent struct {
	ProposalID   string          `json:"proposal_id"`
	Operation    string          `json:"operation"`
	PreviousHash string          `json:"previous_hash"`
	Evidence     json.RawMessage `json:"evidence"`
	CreatedAt    time.Time       `json:"created_at"`
}

func VerifyReceipt(r Receipt) bool {
	key, err := base64.RawStdEncoding.DecodeString(r.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	signature, err := base64.RawStdEncoding.DecodeString(r.Signature)
	if err != nil {
		return false
	}
	content := ReceiptContent{r.ProposalID, r.Operation, r.PreviousHash, r.Evidence, r.CreatedAt.UTC().Truncate(time.Microsecond)}
	return Digest(content) == r.Hash && ed25519.Verify(key, []byte(r.Hash), signature)
}

// Admission uses socket-origin addresses (or an explicitly validated trusted
// proxy chain). No model output reaches this path. Expiry works locally even
// while Rori is unavailable. An empty policy set means no approved restriction.
type Admission struct {
	mu       sync.Mutex
	snapshot EnforcementSnapshot
	buckets  map[string]bucket
}
type bucket struct {
	window int64
	count  int
}
type Verdict struct {
	Status         int
	PolicyID, Hash string
	RetryAfter     int
}

func (a *Admission) Load(s EnforcementSnapshot, pinned string) bool {
	if !s.Verify(pinned) || s.IssuedAt.IsZero() || s.ValidUntil.Sub(s.IssuedAt) <= 0 || s.ValidUntil.Sub(s.IssuedAt) > 2*time.Minute {
		return false
	}
	for _, p := range s.Policies {
		if p.AssetID != s.AssetID || !Has([]string{"block_ip", "rate_limit"}, p.Action) {
			return false
		}
		if _, err := netip.ParseAddr(p.Address); err != nil {
			return false
		}
		if p.Action == "rate_limit" && (p.LimitPerMinute < 1 || p.LimitPerMinute > 600) {
			return false
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.snapshot.IssuedAt.IsZero() && s.IssuedAt.Before(a.snapshot.IssuedAt) {
		return false
	}
	a.snapshot = s
	if a.buckets == nil {
		a.buckets = map[string]bucket{}
	}
	return true
}
func (a *Admission) Check(address string, now time.Time) Verdict {
	addr, err := netip.ParseAddr(address)
	if err != nil {
		return Verdict{Status: 400}
	}
	address = addr.Unmap().String()
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.buckets) > 4096 {
		for key, b := range a.buckets {
			if b.window != now.Unix()/60 {
				delete(a.buckets, key)
			}
		}
	}
	for _, p := range a.snapshot.Policies {
		if p.Address != address || !now.Before(p.Until) || !now.Before(a.snapshot.ValidUntil) {
			continue
		}
		if p.Action == "block_ip" {
			return Verdict{403, p.ID, p.Hash, int(p.Until.Sub(now).Seconds()) + 1}
		}
		key := p.ID + ":" + address
		b := a.buckets[key]
		window := now.Unix() / 60
		if b.window != window {
			b = bucket{window: window}
		}
		b.count++
		a.buckets[key] = b
		if b.count > p.LimitPerMinute {
			return Verdict{429, p.ID, p.Hash, 60 - int(now.Unix()%60)}
		}
	}
	return Verdict{Status: 200}
}
