// Command mockopenai provides a deterministic Responses API subset for the
// credential-free full-stack recovery test. It is never used by the normal
// deployment.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type request struct {
	Instructions string            `json:"instructions"`
	Input        []json.RawMessage `json:"input"`
	Text         json.RawMessage   `json:"text"`
	Tools        []struct {
		Name string `json:"name"`
	} `json:"tools"`
}

// submitsReport reports whether the caller ends its job with a submit_report
// call, as specialists with function tools do.
func (r request) submitsReport() bool {
	for _, tool := range r.Tools {
		if tool.Name == "submit_report" {
			return true
		}
	}
	return false
}

var sequence atomic.Uint64

func main() {
	if len(os.Args) == 2 && os.Args[1] == "health" {
		client := http.Client{Timeout: time.Second}
		resp, err := client.Get("http://127.0.0.1:8090/healthz")
		if err != nil {
			panic(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			panic(fmt.Sprintf("unhealthy: %d", resp.StatusCode))
		}
		return
	}
	delay, err := time.ParseDuration(value("MOCK_DELAY", "0s"))
	if err != nil {
		panic(err)
	}
	server := &http.Server{Addr: value("MOCK_LISTEN", ":8090"), Handler: newHandler(delay), ReadHeaderTimeout: 2 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	slog.Info("mock.started", "address", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		panic(err)
	}
}

func newHandler(delay time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			jsonResponse(w, http.StatusUnauthorized, map[string]string{"error": "missing bearer token"})
			return
		}
		var in request
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := decoder.Decode(&in); err != nil {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		id := fmt.Sprintf("mock-%06d", sequence.Add(1))
		output := []any{map[string]any{"type": "reasoning", "id": "reasoning-" + id, "encrypted_content": "opaque-test-checkpoint"}}
		if submits := in.submitsReport(); submits || (len(in.Text) > 0 && string(in.Text) != "null") {
			role := "specialist"
			fields := map[string]any{}
			if strings.Contains(in.Instructions, "You are the Critic") {
				role = "critic"
				fields["score"], fields["verdict"] = 8, "accept"
			}
			fields["summary"] = "Simulated " + role + " report from the mock provider."
			fields["findings"] = []string{"Simulated finding: no model was called and the request was not assessed."}
			fields["evidence"] = []string{"Simulated evidence: the mock provider returns the same text for every assignment."}
			fields["uncertainties"] = []string{"Everything in this report is simulated."}
			fields["follow_ups"] = []string{"Configure a model provider to get a real report."}
			report, _ := json.Marshal(fields)
			if submits {
				output = append(output, functionCall(id, "submit_report", string(report)))
			} else {
				output = append(output, message(string(report)))
			}
		} else if hasToolOutput(in.Input) {
			output = append(output, message("Simulated answer from the mock provider. No model was called and this text does not depend on the request. Configure a model provider to get a real answer."))
		} else {
			arguments, _ := json.Marshal(map[string]any{
				"objective":        "Simulated assignment from the mock provider.",
				"context":          "The mock provider did not read the request.",
				"success_criteria": []string{"Return a simulated report"},
				"project_id":       "",
			})
			output = append(output, functionCall(id, "delegate_research", string(arguments)))
		}
		jsonResponse(w, http.StatusOK, map[string]any{
			"id": id, "status": "completed", "output": output,
			"usage": map[string]int{"input_tokens": 10, "output_tokens": 10},
		})
	})

	return mux
}

func functionCall(id, name, arguments string) map[string]any {
	return map[string]any{"type": "function_call", "call_id": "call-" + id, "name": name, "arguments": arguments}
}

func value(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func hasToolOutput(input []json.RawMessage) bool {
	for _, raw := range input {
		var item struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &item) == nil && item.Type == "function_call_output" {
			return true
		}
	}
	return false
}

func message(text string) map[string]any {
	return map[string]any{"type": "message", "role": "assistant", "content": []map[string]string{{"type": "output_text", "text": text}}}
}

func jsonResponse(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
