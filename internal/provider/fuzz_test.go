package provider

import (
	"net/http"
	"testing"
)

func FuzzProviderErrorBody(f *testing.F) {
	f.Add(429, []byte(`{"error":{"code":"rate_limit_exceeded"}}`))
	f.Fuzz(func(t *testing.T, status int, body []byte) {
		if status < 100 || status > 999 {
			return
		}
		_ = NewHTTPError("test", status, "", http.Header{}, body).Error()
	})
}
