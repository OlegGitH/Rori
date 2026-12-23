package device

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	HeaderDevice    = "X-Jarvis-Device"
	HeaderTimestamp = "X-Jarvis-Timestamp"
	HeaderNonce     = "X-Jarvis-Nonce"
	HeaderSignature = "X-Jarvis-Signature"
)

func NewNonce() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func RequestMessage(deviceID, timestamp, nonce, method, requestURI string, body []byte) []byte {
	digest := sha256.Sum256(body)
	return []byte(strings.Join([]string{deviceID, timestamp, nonce, method, requestURI, hex.EncodeToString(digest[:])}, "\n"))
}

func SignRequest(req *http.Request, body []byte, deviceID string, private ed25519.PrivateKey, now time.Time) error {
	if len(private) != ed25519.PrivateKeySize {
		return errors.New("invalid Ed25519 private key")
	}
	nonce, err := NewNonce()
	if err != nil {
		return err
	}
	timestamp := strconv.FormatInt(now.UTC().Unix(), 10)
	signature := ed25519.Sign(private, RequestMessage(deviceID, timestamp, nonce, req.Method, req.URL.RequestURI(), body))
	req.Header.Set(HeaderDevice, deviceID)
	req.Header.Set(HeaderTimestamp, timestamp)
	req.Header.Set(HeaderNonce, nonce)
	req.Header.Set(HeaderSignature, base64.RawStdEncoding.EncodeToString(signature))
	return nil
}

func VerifyRequest(req *http.Request, body []byte, public ed25519.PublicKey, now time.Time) (string, error) {
	if len(public) != ed25519.PublicKeySize {
		return "", errors.New("invalid Ed25519 public key")
	}
	timestamp := req.Header.Get(HeaderTimestamp)
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > 5*time.Minute {
		return "", errors.New("expired device request")
	}
	nonce := req.Header.Get(HeaderNonce)
	if len(nonce) != 32 {
		return "", errors.New("invalid device nonce")
	}
	if _, err = hex.DecodeString(nonce); err != nil {
		return "", errors.New("invalid device nonce")
	}
	signature, err := base64.RawStdEncoding.DecodeString(req.Header.Get(HeaderSignature))
	if err != nil || !ed25519.Verify(public, RequestMessage(req.Header.Get(HeaderDevice), timestamp, nonce, req.Method, req.URL.RequestURI(), body), signature) {
		return "", fmt.Errorf("invalid device request signature")
	}
	return nonce, nil
}
