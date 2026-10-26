package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

func VerifyWebhook(body []byte, signature, secret string, now time.Time) error {
	if len(body) == 0 || len(body) > 1<<20 || signature == "" || secret == "" {
		return ErrInvalidToken
	}
	var timestamp string
	var signatures []string
	for _, part := range strings.Split(signature, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || len(signatures) == 0 {
		return ErrInvalidToken
	}
	signedAt := time.Unix(seconds, 0)
	if delta := now.Sub(signedAt); delta > 5*time.Minute || delta < -5*time.Minute {
		return errors.New("stale webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	for _, encoded := range signatures {
		actual, decodeErr := hex.DecodeString(encoded)
		if decodeErr == nil && hmac.Equal(actual, expected) {
			return nil
		}
	}
	return ErrInvalidToken
}
