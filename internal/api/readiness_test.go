package api

import (
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

func statusOf(readiness Readiness, key string) string {
	for _, check := range readiness.Checks {
		if check.Key == key {
			return check.Status
		}
	}
	return ""
}

func TestReadinessRules(t *testing.T) {
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	daily, monthly := 25.0, 300.0
	budget := state.BudgetStatus{Settings: state.BudgetSettings{DailyUSD: &daily, MonthlyUSD: &monthly}, SpentTodayUSD: 3}
	recent := now.Add(-5 * time.Minute)

	// A fresh installation: nothing connected, no worker heartbeat.
	fresh := buildReadiness(state.ReadinessFacts{}, budget, nil, now)
	if fresh.Status != "blocked" || statusOf(fresh, "providers") != "blocked" || statusOf(fresh, "worker") != "attention" || statusOf(fresh, "computers") != "info" {
		t.Fatalf("fresh=%+v", fresh)
	}

	// Everything in place.
	ready := buildReadinessWithPresence(state.ReadinessFacts{LastStewardCycle: &recent, ConnectedProviders: []string{"anthropic"}, PolicyVersion: 3, ActiveDevices: 1, OnlineDevices: 1}, budget, map[string]bool{"openai": true}, workerPresence{Workflow: 1, Activity: 1, Observed: true}, now)
	if ready.Status != "ready" || !strings.Contains(ready.Checks[0].Detail, "Anthropic") || strings.Contains(ready.Checks[0].Detail, "OpenAI") {
		t.Fatalf("ready=%+v", ready)
	}

	// Waiting work raises attention; a silent worker and a spent budget block.
	stale := now.Add(-2 * time.Hour)
	spent := budget
	spent.SpentTodayUSD = 25
	attention := buildReadiness(state.ReadinessFacts{LastStewardCycle: &recent, ConnectedProviders: []string{"openai"}, PolicyVersion: 1, PendingApprovals: 2, WaitingRuns: 1, ActiveDevices: 1, OnlineDevices: 1}, budget, nil, now)
	if attention.Status != "attention" || statusOf(attention, "approvals") != "attention" || statusOf(attention, "waiting") != "attention" {
		t.Fatalf("attention=%+v", attention)
	}
	blocked := buildReadiness(state.ReadinessFacts{LastStewardCycle: &stale, ConnectedProviders: []string{"openai"}, PolicyVersion: 1, ActiveDevices: 1, OnlineDevices: 1}, spent, nil, now)
	if blocked.Status != "blocked" || statusOf(blocked, "worker") != "attention" || statusOf(blocked, "budget") != "blocked" {
		t.Fatalf("blocked=%+v", blocked)
	}
	unlimited := buildReadiness(state.ReadinessFacts{LastStewardCycle: &recent, ConnectedProviders: []string{"openai"}, PolicyVersion: 1, ActiveDevices: 1, OnlineDevices: 1}, state.BudgetStatus{}, nil, now)
	if statusOf(unlimited, "budget") != "attention" {
		t.Fatalf("unlimited budget=%+v", unlimited)
	}
}

func TestReadinessDoesNotEquateRegistrationWithConnectivity(t *testing.T) {
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	daily := 25.0
	for _, tc := range []struct {
		online int
		want   string
		detail string
	}{
		{0, "attention", "0 computers with a heartbeat in the last 90 seconds. Connectivity does not establish tool authority or execution capability. 2 registered computers are without a heartbeat in the last 90 seconds."},
		{1, "attention", "1 computer with a heartbeat in the last 90 seconds. Connectivity does not establish tool authority or execution capability. 1 registered computer is without a heartbeat in the last 90 seconds."},
		{2, "ok", "2 computers with a heartbeat in the last 90 seconds. Connectivity does not establish tool authority or execution capability."},
	} {
		value := buildReadiness(state.ReadinessFacts{ActiveDevices: 2, OnlineDevices: tc.online}, state.BudgetStatus{Settings: state.BudgetSettings{DailyUSD: &daily}}, nil, now)
		for _, check := range value.Checks {
			if check.Key == "computers" && (check.Status != tc.want || check.Detail != tc.detail) {
				t.Fatalf("online=%d check=%+v", tc.online, check)
			}
		}
	}
}
