package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

// ReadinessCheck is one item of the console's readiness checklist. Status is
// "ok", "attention", "blocked", or "info" (optional capability).
type ReadinessCheck struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Status      string `json:"status"`
	Detail      string `json:"detail"`
	Action      string `json:"action,omitempty"`
	ActionLabel string `json:"action_label,omitempty"`
}

// Readiness answers "can this installation run work right now, and what
// needs me?" Status is "blocked" when work cannot run, "attention" when it
// runs but something waits on an operator, and "ready" otherwise.
type Readiness struct {
	Status      string           `json:"status"`
	Checks      []ReadinessCheck `json:"checks"`
	GeneratedAt time.Time        `json:"generated_at"`
}

var providerNames = map[string]string{"openai": "OpenAI", "codex": "OpenAI", "anthropic": "Anthropic", "google-gemini": "Gemini", "perplexity": "Perplexity", "mistral": "Mistral", "groq": "Groq", "openrouter": "OpenRouter", "huggingface": "Hugging Face", "apinex": "APINex", "local": "Local model"}

func (s *Server) readiness(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.EnsureBudget(r.Context(), s.BudgetDefaults); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	facts, err := s.Store.ReadinessFacts(r.Context())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	budget, err := s.Store.Budget(r.Context())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	now := time.Now()
	presence, _ := s.observeWorkerPresence(r.Context())
	write(w, http.StatusOK, buildReadinessWithPresence(facts, budget, s.Steward.EnvironmentProviders, presence, now))
}

func buildReadiness(facts state.ReadinessFacts, budget state.BudgetStatus, environment map[string]bool, now time.Time) Readiness {
	return buildReadinessWithPresence(facts, budget, environment, workerPresence{}, now)
}

func buildReadinessWithPresence(facts state.ReadinessFacts, budget state.BudgetStatus, environment map[string]bool, presence workerPresence, now time.Time) Readiness {
	var checks []ReadinessCheck
	providers := map[string]bool{}
	for _, name := range facts.ConnectedProviders {
		providers[providerNames[name]] = true
	}
	delete(providers, "")
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		check := ReadinessCheck{Key: "providers", Label: "Model provider", Status: "blocked", Detail: "No saved successful provider test or configured environment credential was found.", Action: "/settings/vault", ActionLabel: "Connect a provider"}
		for name, configured := range environment {
			if configured && providerNames[name] != "" {
				check.Status = "attention"
				check.Detail = "Environment credentials are configured but have not been verified here. Test the intended provider; usable credit and model access are unknown."
				break
			}
		}
		checks = append(checks, check)
	} else {
		checks = append(checks, ReadinessCheck{Key: "providers", Label: "Model provider", Status: "ok", Detail: "Last saved connection tests passed for " + strings.Join(names, ", ") + ". This is not a live credit, quota or model-capacity check."})
	}

	checks = append(checks, workerReadiness(presence, now))

	if facts.PolicyVersion > 0 {
		checks = append(checks, ReadinessCheck{Key: "routing", Label: "Model routing", Status: "ok", Detail: fmt.Sprintf("Routing policy v%d is active.", facts.PolicyVersion), Action: "/models", ActionLabel: "Review routing"})
	} else {
		checks = append(checks, ReadinessCheck{Key: "routing", Label: "Model routing", Status: "attention", Detail: "No routing policy yet; runs use the configured models.", Action: "/models", ActionLabel: "Open models"})
	}

	checks = append(checks, budgetCheck(budget))

	if facts.PendingApprovals > 0 {
		checks = append(checks, ReadinessCheck{Key: "approvals", Label: "Approvals", Status: "attention", Detail: fmt.Sprintf("%d command%s waiting for your decision.", facts.PendingApprovals, plural(facts.PendingApprovals, " is", "s are")), Action: "/approvals", ActionLabel: "Review approvals"})
	} else {
		checks = append(checks, ReadinessCheck{Key: "approvals", Label: "Approvals", Status: "ok", Detail: "Nothing is waiting for approval."})
	}
	if facts.WaitingRuns > 0 {
		checks = append(checks, ReadinessCheck{Key: "waiting", Label: "Paused runs", Status: "attention", Detail: fmt.Sprintf("%d run%s paused on provider credits or a budget limit.", facts.WaitingRuns, plural(facts.WaitingRuns, " is", "s are")), Action: "/missions", ActionLabel: "Open runs"})
	}
	if facts.ActiveDevices == 0 {
		checks = append(checks, ReadinessCheck{Key: "computers", Label: "Computers", Status: "info", Detail: "Optional: no computer is registered, so agents cannot read files or run commands.", Action: "/devices", ActionLabel: "Register a computer"})
	} else {
		check := ReadinessCheck{Key: "computers", Label: "Computers", Status: "ok", Detail: fmt.Sprintf("%d computer%s with a heartbeat in the last 90 seconds. Connectivity does not establish tool authority or execution capability.", facts.OnlineDevices, plural(facts.OnlineDevices, "", "s"))}
		if stale := facts.ActiveDevices - facts.OnlineDevices; stale > 0 {
			check.Status = "attention"
			check.Detail += fmt.Sprintf(" %d registered computer%s without a heartbeat in the last 90 seconds.", stale, plural(stale, " is", "s are"))
			check.Action, check.ActionLabel = "/devices", "Check computers"
		}
		checks = append(checks, check)
	}

	status := "ready"
	for _, check := range checks {
		if check.Status == "blocked" {
			status = "blocked"
			break
		}
		if check.Status == "attention" {
			status = "attention"
		}
	}
	return Readiness{Status: status, Checks: checks, GeneratedAt: now.UTC()}
}

func budgetCheck(budget state.BudgetStatus) ReadinessCheck {
	check := ReadinessCheck{Key: "budget", Label: "Budget", Status: "ok", Action: "/costs", ActionLabel: "Open costs"}
	daily, monthly := budget.Settings.DailyUSD, budget.Settings.MonthlyUSD
	switch {
	case daily != nil && budget.SpentTodayUSD >= *daily:
		check.Status, check.Detail = "blocked", fmt.Sprintf("Today's budget of $%.2f is spent; new runs are refused until it resets.", *daily)
	case monthly != nil && budget.SpentMonthUSD >= *monthly:
		check.Status, check.Detail = "blocked", fmt.Sprintf("This month's budget of $%.2f is spent; new runs are refused until it resets.", *monthly)
	case daily != nil && budget.SpentTodayUSD >= 0.8**daily:
		check.Status, check.Detail = "attention", fmt.Sprintf("$%.2f of today's $%.2f budget is spent.", budget.SpentTodayUSD, *daily)
	case monthly != nil && budget.SpentMonthUSD >= 0.8**monthly:
		check.Status, check.Detail = "attention", fmt.Sprintf("$%.2f of this month's $%.2f budget is spent.", budget.SpentMonthUSD, *monthly)
	case daily != nil:
		check.Detail = fmt.Sprintf("$%.2f of $%.2f spent today.", budget.SpentTodayUSD, *daily)
	default:
		check.Status, check.Detail = "attention", "No daily limit is set; spending is not capped per day."
	}
	return check
}

func roundDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
