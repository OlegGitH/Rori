package identity

import (
	"testing"
	"time"
)

func FuzzVerifyWebhook(f *testing.F) {
	f.Add([]byte(`{"id":"evt"}`), "t=0,v1=bad", "secret")
	f.Fuzz(func(t *testing.T, body []byte, signature, secret string) {
		_ = VerifyWebhook(body, signature, secret, time.Now())
	})
}
