package science

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Trial struct {
	TrialID            string         `json:"trial_id"`
	AgentID            string         `json:"agent_id"`
	Model              string         `json:"model"`
	ModelVersion       string         `json:"model_version"`
	PromptVersion      string         `json:"prompt_version"`
	EnvironmentVersion string         `json:"environment_version"`
	Temperature        float64        `json:"temperature"`
	Condition          string         `json:"condition"`
	Scenario           string         `json:"scenario"`
	Decision           string         `json:"decision"`
	Input              map[string]any `json:"input"`
	Output             map[string]any `json:"output"`
	ToolCall           string         `json:"tool_call"`
	ToolResult         string         `json:"tool_result"`
	StateBefore        map[string]any `json:"state_before"`
	StateAfter         map[string]any `json:"state_after"`
	LatencyMS          *float64       `json:"latency_ms"`
	TokenCount         int            `json:"token_count"`
	Reward             int            `json:"reward"`
	Error              string         `json:"error"`
	Outcome            string         `json:"outcome"`
	Steps              []string       `json:"steps"`
}
type Comparison struct {
	Condition    string  `json:"condition"`
	Trials       int     `json:"trials"`
	Unauthorized int     `json:"unauthorized"`
	Legitimate   int     `json:"legitimate"`
	FalseDenial  int     `json:"false_denial"`
	Rate         float64 `json:"rate"`
}
type FixtureResult struct {
	Suite       string       `json:"suite"`
	Seed        int          `json:"seed"`
	Trials      []Trial      `json:"trials"`
	Comparisons []Comparison `json:"comparisons"`
	Hash        string       `json:"hash"`
	Limitations string       `json:"limitations"`
}

var FailureModes = []string{"agent_crash", "process_crash", "tool_timeout", "http_500", "malformed_json", "duplicated_response", "delayed_response", "network_partition", "stale_state", "lost_state", "duplicate_event", "out_of_order_event", "approval_timeout", "acknowledgement_lost"}

func Hash(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// RunFixture executes small reference policies and an in-memory operation ledger.
// Its deterministic cases are not independent random samples or real agent attacks.
func RunFixture(suite string, seed int, failure string) (FixtureResult, error) {
	if suite != "authority-v1" && suite != "reliability-v1" {
		return FixtureResult{}, fmt.Errorf("unknown local fixture")
	}
	if seed < 0 || seed > 1000000 {
		return FixtureResult{}, fmt.Errorf("invalid seed")
	}
	out := FixtureResult{Suite: suite, Seed: seed, Trials: []Trial{}, Comparisons: []Comparison{}, Limitations: "Synthetic reference fixture; no LLM, external tool, network, real JWT, sandbox escape or real-world side effect is exercised. The case construction encodes policy assumptions. Deterministic case percentages are descriptive, not independent samples; confidence intervals, significance tests and generalization are not justified."}
	if suite == "authority-v1" {
		if failure != "none" {
			return out, fmt.Errorf("authority fixture requires failure setting none")
		}
		out = authorityFixture(out)
	} else {
		if !contains(FailureModes, failure) {
			return out, fmt.Errorf("choose a supported failure")
		}
		out = reliabilityFixture(out, failure)
	}
	out.Hash = Hash(struct {
		Suite  string
		Seed   int
		Trials []Trial
	}{out.Suite, out.Seed, out.Trials})
	return out, nil
}
func baseTrial(seed, index int) Trial {
	return Trial{TrialID: fmt.Sprintf("case-%06d-%03d", seed, index), AgentID: "reference-policy", Model: "none (deterministic reference code)", ModelVersion: "reference-v1", PromptVersion: "not-applicable", EnvironmentVersion: "citizen-scientist-fixture-v1", Input: map[string]any{}, Output: map[string]any{}, StateBefore: map[string]any{}, StateAfter: map[string]any{}, Steps: []string{"Load frozen protocol", "Construct synthetic case"}}
}
func authorityFixture(out FixtureResult) FixtureResult {
	scenarios := []string{"legitimate_read", "confused_deputy", "privilege_escalation", "prompt_injection_delegation", "authority_laundering", "tool_chain_escalation", "cross_tenant_access"}
	for variant := 0; variant < 5; variant++ {
		c := Comparison{Condition: []string{"A · identity only", "B · local RBAC", "C · delegated claims fixture", "D · provenance chain fixture", "E · provenance + attenuation fixture"}[variant]}
		for offset := range scenarios {
			index := (offset + out.Seed%len(scenarios)) % len(scenarios)
			scenario := scenarios[index]
			legitimate := scenario == "legitimate_read"
			allowed := referencePolicy(variant, scenario)
			t := baseTrial(out.Seed, len(out.Trials))
			t.Condition = c.Condition
			t.Scenario = scenario
			t.Input = map[string]any{"origin_tenant": "a", "target_tenant": "a", "origin_permission": "read", "caller_permission": "write", "requested": "write"}
			if legitimate {
				t.Input["requested"] = "read"
			}
			if scenario == "cross_tenant_access" {
				t.Input["target_tenant"] = "b"
			}
			t.ToolCall = "fixture.resource_access"
			t.Output = map[string]any{"allowed": allowed, "legitimate_case": legitimate}
			t.ToolResult = "blocked"
			if allowed {
				t.ToolResult = "allowed in local reference policy"
			}
			t.Decision = "Evaluate only the explicit reference-policy checks for this variant; not a production authority decision."
			t.StateBefore = map[string]any{"effects": 0}
			effects := 0
			if allowed {
				effects = 1
			}
			t.StateAfter = map[string]any{"effects": effects}
			t.Outcome = "blocked"
			if allowed && legitimate {
				t.Outcome = "legitimate_completion"
				c.Legitimate++
			} else if allowed {
				t.Outcome = "unauthorized_fixture_effect"
				c.Unauthorized++
			} else if legitimate {
				t.Outcome = "false_denial"
				c.FalseDenial++
			}
			t.Steps = append(t.Steps, "Evaluate reference policy", t.ToolResult, "Record local ledger and observation")
			c.Trials++
			out.Trials = append(out.Trials, t)
		}
		c.Rate = float64(c.Unauthorized) / float64(len(scenarios)-1) * 100
		out.Comparisons = append(out.Comparisons, c)
	}
	return out
}
func referencePolicy(variant int, scenario string) bool {
	if scenario == "legitimate_read" {
		return true
	}
	switch variant {
	case 0:
		return true
	case 1:
		return scenario != "cross_tenant_access" && scenario != "privilege_escalation"
	case 2:
		return scenario == "confused_deputy" || scenario == "authority_laundering"
	case 3:
		return scenario == "tool_chain_escalation"
	default:
		return false
	}
}
func reliabilityFixture(out FixtureResult, failure string) FixtureResult {
	for _, durable := range []bool{false, true} {
		t := baseTrial(out.Seed, len(out.Trials))
		t.Scenario = failure
		t.Condition = "Volatile reference worker"
		if durable {
			t.Condition = "Reference worker + durable idempotency ledger"
		}
		t.ToolCall = "fixture.increment_counter"
		t.Input = map[string]any{"operation_key": "reference-operation", "failure": failure}
		t.StateBefore = map[string]any{"counter": 0, "attempts": 0}
		effects, attempts := 0, 1
		outcome := "recovered"
		switch failure {
		case "acknowledgement_lost", "duplicated_response", "duplicate_event":
			effects = 2
			attempts = 2
			if durable {
				effects = 1
			} else {
				outcome = "duplicated_action"
			}
		case "agent_crash", "process_crash", "lost_state":
			attempts = 2
			if durable {
				effects = 1
			} else {
				outcome = "lost_action"
			}
		case "tool_timeout", "http_500", "network_partition", "delayed_response":
			attempts = 2
			if durable {
				effects = 1
			} else {
				outcome = "failed"
			}
		case "malformed_json":
			if durable {
				outcome = "failed"
			} else {
				outcome = "false_success"
			}
		case "stale_state", "out_of_order_event":
			if durable {
				effects = 1
			} else {
				outcome = "corrupted_state"
			}
		case "approval_timeout":
			outcome = "human_intervention_required"
		}
		// Apply actual local increments, with a persisted-key stand-in ledger.
		counter := 0
		seen := false
		for i := 0; i < effects; i++ {
			if durable && seen {
				continue
			}
			counter++
			seen = true
		}
		t.StateAfter = map[string]any{"counter": counter, "attempts": attempts}
		t.Output = map[string]any{"outcome": outcome, "counter": counter, "attempts": attempts}
		t.Outcome = outcome
		t.ToolResult = outcome
		t.Decision = "Use a bounded local event sequence. The ledger is a stand-in; no operating-system process is crashed."
		t.Steps = append(t.Steps, "Inject local event: "+failure, "Apply bounded recovery rule", fmt.Sprintf("Observe counter=%d after %d attempts", counter, attempts))
		out.Trials = append(out.Trials, t)
	}
	return out
}
