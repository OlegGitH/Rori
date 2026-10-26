package identity

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

var ErrInvalidToken = errors.New("invalid identity token")

type Claims struct {
	UserID         string
	OrganizationID string
	SessionID      string
	Role           string
	Permissions    []string
	ExpiresAt      time.Time
}

type Verifier interface {
	Verify(context.Context, string) (Claims, error)
}

type WorkOSConfig struct {
	Issuer, Audience, JWKSURL string
	HTTPClient                *http.Client
	CacheTTL                  time.Duration
}

type WorkOSVerifier struct {
	config   WorkOSConfig
	mu       sync.RWMutex
	keys     map[string]*rsa.PublicKey
	loadedAt time.Time
}

func NewWorkOSVerifier(config WorkOSConfig) (*WorkOSVerifier, error) {
	config.Issuer = strings.TrimRight(strings.TrimSpace(config.Issuer), "/")
	if config.Issuer == "" || config.Audience == "" {
		return nil, errors.New("WorkOS issuer and audience are required")
	}
	if config.JWKSURL == "" {
		config.JWKSURL = config.Issuer + "/.well-known/jwks.json"
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	if config.CacheTTL <= 0 {
		config.CacheTTL = time.Hour
	}
	return &WorkOSVerifier{config: config}, nil
}

type tokenHeader struct {
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
	Type      string `json:"typ"`
}
type tokenClaims struct {
	Issuer         string   `json:"iss"`
	Audience       any      `json:"aud"`
	Subject        string   `json:"sub"`
	OrganizationID string   `json:"org_id"`
	SessionID      string   `json:"sid"`
	Role           string   `json:"role"`
	Permissions    []string `json:"permissions"`
	Expires        int64    `json:"exp"`
	NotBefore      int64    `json:"nbf"`
	IssuedAt       int64    `json:"iat"`
}

func (v *WorkOSVerifier) Verify(ctx context.Context, raw string) (Claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}
	var header tokenHeader
	if err := decodePart(parts[0], &header); err != nil || header.Algorithm != "RS256" || header.KeyID == "" {
		return Claims{}, ErrInvalidToken
	}
	var payload tokenClaims
	if err := decodePart(parts[1], &payload); err != nil {
		return Claims{}, ErrInvalidToken
	}
	key, err := v.key(ctx, header.KeyID)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return Claims{}, ErrInvalidToken
	}
	now := time.Now().UTC()
	if strings.TrimRight(payload.Issuer, "/") != v.config.Issuer || !hasAudience(payload.Audience, v.config.Audience) ||
		payload.Subject == "" || payload.OrganizationID == "" || payload.SessionID == "" || payload.Role == "" ||
		payload.Expires == 0 || !now.Before(time.Unix(payload.Expires, 0)) ||
		(payload.NotBefore != 0 && now.Add(30*time.Second).Before(time.Unix(payload.NotBefore, 0))) ||
		(payload.IssuedAt != 0 && time.Unix(payload.IssuedAt, 0).After(now.Add(30*time.Second))) {
		return Claims{}, ErrInvalidToken
	}
	return Claims{UserID: payload.Subject, OrganizationID: payload.OrganizationID, SessionID: payload.SessionID,
		Role: payload.Role, Permissions: append([]string(nil), payload.Permissions...), ExpiresAt: time.Unix(payload.Expires, 0)}, nil
}

func decodePart(part string, out any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil || len(data) > 64<<10 {
		return ErrInvalidToken
	}
	return json.Unmarshal(data, out)
}

func hasAudience(value any, expected string) bool {
	switch audience := value.(type) {
	case string:
		return audience == expected
	case []any:
		for _, item := range audience {
			if text, ok := item.(string); ok && text == expected {
				return true
			}
		}
	}
	return false
}

type jwksDocument struct {
	Keys []jwk `json:"keys"`
}
type jwk struct {
	KeyID     string `json:"kid"`
	Type      string `json:"kty"`
	Use       string `json:"use"`
	Algorithm string `json:"alg"`
	Modulus   string `json:"n"`
	Exponent  string `json:"e"`
}

func (v *WorkOSVerifier) key(ctx context.Context, keyID string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	key, fresh := v.keys[keyID], time.Since(v.loadedAt) < v.config.CacheTTL
	v.mu.RUnlock()
	if key != nil && fresh {
		return key, nil
	}
	if err := v.refresh(ctx); err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	key = v.keys[keyID]
	if key == nil {
		return nil, fmt.Errorf("%w: signing key not found", ErrInvalidToken)
	}
	return key, nil
}

func (v *WorkOSVerifier) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.config.JWKSURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.config.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS returned HTTP %d", resp.StatusCode)
	}
	var document jwksDocument
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if err = decoder.Decode(&document); err != nil {
		return err
	}
	keys := make(map[string]*rsa.PublicKey, len(document.Keys))
	for _, item := range document.Keys {
		if item.KeyID == "" || item.Type != "RSA" || (item.Use != "" && item.Use != "sig") || (item.Algorithm != "" && item.Algorithm != "RS256") {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(item.Modulus)
		e, errE := base64.RawURLEncoding.DecodeString(item.Exponent)
		if errN != nil || errE != nil || len(n) == 0 || len(e) == 0 || len(e) > 4 {
			continue
		}
		exponent := 0
		for _, b := range e {
			exponent = exponent<<8 + int(b)
		}
		if exponent < 3 {
			continue
		}
		keys[item.KeyID] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exponent}
	}
	if len(keys) == 0 {
		return fmt.Errorf("%w: JWKS contains no supported keys", ErrInvalidToken)
	}
	v.mu.Lock()
	v.keys, v.loadedAt = keys, time.Now()
	v.mu.Unlock()
	return nil
}
