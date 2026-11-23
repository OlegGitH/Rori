package cyberguard

import (
	"crypto/ed25519"
	"encoding/base64"
	"time"
)

// Intelligence shares a rule definition only. It deliberately has no fields for
// addresses, raw events, assets, organizations, victims, credentials or model text.
type Intelligence struct {
	Version       int       `json:"version"`
	ID            string    `json:"id"`
	Kind          string    `json:"event_kind"`
	Threshold     int       `json:"threshold"`
	WindowSeconds int       `json:"window_seconds"`
	Severity      string    `json:"severity"`
	IssuedAt      time.Time `json:"issued_at"`
	ExpiresAt     time.Time `json:"expires_at"`
}
type SignedIntelligence struct {
	Content   Intelligence `json:"content"`
	PublicKey string       `json:"public_key"`
	Signature string       `json:"signature"`
}

func (i SignedIntelligence) Verify(pinned string, now time.Time) bool {
	p := PatternInput{ProjectID: "validation", Name: "Shared structural rule", Kind: i.Content.Kind, Threshold: i.Content.Threshold, WindowSeconds: i.Content.WindowSeconds, Severity: i.Content.Severity, Key: "validation"}
	if p.Validate() != nil || i.Content.Version != 1 || i.Content.ID == "" || len(i.Content.ID) > 128 || i.PublicKey != pinned || i.Content.IssuedAt.After(now.Add(time.Minute)) || !i.Content.ExpiresAt.After(now) || i.Content.ExpiresAt.Sub(i.Content.IssuedAt) > 7*24*time.Hour || !i.Content.ExpiresAt.After(i.Content.IssuedAt) {
		return false
	}
	key, e := base64.RawStdEncoding.DecodeString(pinned)
	if e != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	sig, e := base64.RawStdEncoding.DecodeString(i.Signature)
	return e == nil && ed25519.Verify(key, []byte(Digest(i.Content)), sig)
}

type Peer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	Status    string `json:"status"`
}
type IntelligenceRecord struct {
	ID        string             `json:"id"`
	PeerID    *string            `json:"peer_id"`
	Hash      string             `json:"hash"`
	Package   SignedIntelligence `json:"package"`
	Status    string             `json:"status"`
	ExpiresAt time.Time          `json:"expires_at"`
}
