// Package providercheck performs a bounded, minimal model generation to verify
// that an encrypted provider credential can reach the selected model.
package providercheck

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/OlegGitH/Rori/internal/apinex"
	runtimeprovider "github.com/OlegGitH/Rori/internal/provider"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const maxResponseBody = 256 << 10

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

type Result struct {
	Provider          string    `json:"provider"`
	Model             string    `json:"model"`
	Status            string    `json:"status"`
	LatencyMS         int64     `json:"latency_ms"`
	CheckedAt         time.Time `json:"checked_at"`
	Error             string    `json:"error,omitempty"`
	HTTPStatus        int       `json:"http_status,omitempty"`
	ErrorCategory     string    `json:"error_category,omitempty"`
	Retryable         bool      `json:"retryable"`
	RetryAfterSeconds int       `json:"retry_after_seconds,omitempty"`
}

type requestSpec struct {
	endpoint string
	headers  map[string]string
	body     any
	valid    func([]byte) bool
}

var defaultModels = map[string]string{
	"openai":        "gpt-4.1-mini",
	"codex":         "gpt-4.1-mini",
	"anthropic":     "claude-haiku-4-5-20251001",
	"google-gemini": "gemini-3.5-flash-lite",
	"mistral":       "mistral-small-latest",
	"groq":          "llama-3.1-8b-instant",
	"openrouter":    "openai/gpt-oss-20b",
	"perplexity":    "openai/gpt-5.6-luna",
	"huggingface":   "openai/gpt-oss-120b:fastest",
	"apinex":        apinex.ExampleModel,
}

// DefaultModel returns the small model used when the caller does not provide
// an override. Custom providers intentionally require an explicit model.
func DefaultModel(provider string) string { return defaultModels[provider] }

func Check(ctx context.Context, client *http.Client, provider, baseURL, workspaceID, secret, requestedModel string) Result {
	started := time.Now()
	result := Result{Provider: provider, Model: strings.TrimSpace(requestedModel), Status: "failed", CheckedAt: started.UTC()}
	if result.Model == "" {
		result.Model = DefaultModel(provider)
	}
	if strings.TrimSpace(secret) == "" || !modelName.MatchString(result.Model) {
		result.Error = "A valid test model is required"
		return finish(result, started)
	}
	spec, err := buildRequest(provider, strings.TrimSpace(baseURL), strings.TrimSpace(workspaceID), secret, result.Model)
	if err != nil {
		result.Error = err.Error()
		return finish(result, started)
	}
	payload, err := json.Marshal(spec.body)
	if err != nil {
		result.Error = "Could not prepare provider test"
		return finish(result, started)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, spec.endpoint, bytes.NewReader(payload))
	if err != nil {
		result.Error = "Could not prepare provider test"
		return finish(result, started)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range spec.headers {
		req.Header.Set(key, value)
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
		if provider == "apinex" {
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		}
	}
	response, err := client.Do(req)
	if err != nil {
		result.Error = "Could not reach the provider endpoint"
		return finish(result, started)
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBody+1))
	if readErr != nil || len(body) > maxResponseBody {
		result.Error = "Provider returned an unreadable response"
		return finish(result, started)
	}
	result.HTTPStatus = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		failure := runtimeprovider.NewHTTPError(provider, response.StatusCode, "", response.Header, body)
		result.ErrorCategory, result.Error = credentialFailure(failure)
		result.Retryable = failure.Temporary()
		if result.Retryable {
			result.RetryAfterSeconds = min(3600, max(0, int(failure.RetryAfter().Seconds())))
		}
		return finish(result, started)
	}
	if !spec.valid(body) {
		result.Error = "Provider returned no model output"
		return finish(result, started)
	}
	result.Status = "connected"
	return finish(result, started)
}

func finish(result Result, started time.Time) Result {
	result.LatencyMS = time.Since(started).Milliseconds()
	return result
}

func buildRequest(provider, baseURL, workspaceID, secret, model string) (requestSpec, error) {
	switch provider {
	case "openai", "codex":
		endpoint := completeEndpoint(baseURL, "https://api.openai.com/v1/responses", "/responses")
		return checkedSpec(endpoint, map[string]string{"Authorization": "Bearer " + secret}, map[string]any{
			"model": model, "input": "Reply with exactly OK.", "max_output_tokens": 16, "store": false,
		}, hasArray("output"))
	case "google-gemini":
		root := strings.TrimRight(baseURL, "/")
		if root == "" {
			root = "https://generativelanguage.googleapis.com/v1beta"
		}
		model = strings.TrimPrefix(model, "models/")
		endpoint := root + "/models/" + url.PathEscape(model) + ":generateContent"
		return checkedSpec(endpoint, map[string]string{"x-goog-api-key": secret}, map[string]any{
			"contents":         []any{map[string]any{"role": "user", "parts": []any{map[string]string{"text": "Reply with exactly OK."}}}},
			"generationConfig": map[string]any{"maxOutputTokens": 16, "temperature": 0},
		}, hasArray("candidates"))
	case "anthropic":
		endpoint := completeEndpoint(baseURL, "https://api.anthropic.com/v1/messages", "/messages")
		headers := map[string]string{"x-api-key": secret, "anthropic-version": "2023-06-01"}
		if workspaceID != "" {
			headers["anthropic-workspace-id"] = workspaceID
		}
		return checkedSpec(endpoint, headers, map[string]any{
			"model": model, "max_tokens": 16, "messages": []any{map[string]string{"role": "user", "content": "Reply with exactly OK."}},
		}, hasArray("content"))
	case "perplexity":
		endpoint := completeEndpoint(baseURL, "https://api.perplexity.ai/v1/agent", "/agent")
		return checkedSpec(endpoint, map[string]string{"Authorization": "Bearer " + secret}, map[string]any{
			"model": model, "input": "Reply with exactly OK.", "max_output_tokens": 16, "store": false,
		}, hasArray("output"))
	case "mistral", "groq", "openrouter", "huggingface", "apinex", "custom":
		if provider == "apinex" && !apinex.ValidEndpoint(baseURL) {
			return requestSpec{}, fmt.Errorf("APINex requires its official API endpoint")
		}
		defaults := map[string]string{
			"apinex":      apinex.BaseURL + "/chat/completions",
			"mistral":     "https://api.mistral.ai/v1/chat/completions",
			"groq":        "https://api.groq.com/openai/v1/chat/completions",
			"openrouter":  "https://openrouter.ai/api/v1/chat/completions",
			"huggingface": "https://router.huggingface.co/v1/chat/completions",
		}
		if provider == "custom" && baseURL == "" {
			return requestSpec{}, fmt.Errorf("custom provider testing requires an endpoint")
		}
		endpoint := completeEndpoint(baseURL, defaults[provider], "/chat/completions")
		return checkedSpec(endpoint, map[string]string{"Authorization": "Bearer " + secret}, map[string]any{
			"model": model, "max_tokens": 16, "messages": []any{map[string]string{"role": "user", "content": "Reply with exactly OK."}},
		}, hasArray("choices"))
	default:
		return requestSpec{}, fmt.Errorf("provider testing is not supported for %s", provider)
	}
}

func checkedSpec(endpoint string, headers map[string]string, body any, valid func([]byte) bool) (requestSpec, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return requestSpec{}, fmt.Errorf("provider endpoint is invalid")
	}
	loopback := parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "mock-openai"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && loopback) {
		return requestSpec{}, fmt.Errorf("provider endpoint must use HTTPS")
	}
	return requestSpec{endpoint: endpoint, headers: headers, body: body, valid: valid}, nil
}

func completeEndpoint(baseURL, defaultURL, suffix string) string {
	endpoint := strings.TrimRight(baseURL, "/")
	if endpoint == "" {
		return defaultURL
	}
	if strings.HasSuffix(endpoint, suffix) {
		return endpoint
	}
	return endpoint + suffix
}

func hasArray(field string) func([]byte) bool {
	return func(body []byte) bool {
		var value map[string]json.RawMessage
		if json.Unmarshal(body, &value) != nil {
			return false
		}
		var items []json.RawMessage
		return json.Unmarshal(value[field], &items) == nil && len(items) > 0
	}
}

func safeProviderError(status int) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "Credential was rejected by the provider"
	case http.StatusNotFound:
		return "Test model or provider endpoint was not found"
	case http.StatusTooManyRequests:
		return "Provider quota or rate limit blocked the test"
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "Provider rejected the selected test model or request"
	default:
		if status >= 500 {
			return "Provider is temporarily unavailable"
		}
		return fmt.Sprintf("Provider test failed with HTTP %d", status)
	}
}

// Only fixed categories and operator guidance cross the credential boundary.
// Provider error messages may contain echoed secrets and are never returned.
func credentialFailure(failure *runtimeprovider.Error) (string, string) {
	if failure.Status == http.StatusUnauthorized {
		return "authentication", safeProviderError(failure.Status)
	}
	if failure.Exhausted() {
		return "billing", "Provider credit or billing allowance is exhausted. Check this account's API billing and model access; retrying the same key will not restore credit."
	}
	switch failure.Status {
	case http.StatusForbidden:
		return "authentication", safeProviderError(failure.Status)
	case http.StatusTooManyRequests:
		return "rate_limit", "Provider request rate limit reached. Wait for its reset before testing again."
	case http.StatusNotFound:
		return "model", safeProviderError(failure.Status)
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "request", safeProviderError(failure.Status)
	default:
		if failure.Status >= 500 || failure.Temporary() {
			return "unavailable", safeProviderError(failure.Status)
		}
		return "request", safeProviderError(failure.Status)
	}
}
