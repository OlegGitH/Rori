package steward

import (
	"github.com/OlegGitH/Rori/internal/state"
	"slices"
)

// APINexRoutes preserves operator order within a health group, skips disabled
// and unavailable models, and keeps degraded/exhausted routes as last resorts.
// No exploration or fallback can escape this slot's explicit allowlist.
func APINexRoutes(routes []string, profiles []state.ModelProfile) []string {
	byRef := map[string]state.ModelProfile{}
	for _, p := range profiles {
		byRef[p.Reference] = p
	}
	ready, standby := []string{}, []string{}
	for _, ref := range routes {
		p, exists := byRef[ref]
		if !exists || p.Mode == "disabled" || p.Status == "unavailable" {
			continue
		}
		if p.Status == "degraded" || p.Status == "exhausted" {
			standby = append(standby, ref)
		} else {
			ready = append(ready, ref)
		}
	}
	return append(ready, standby...)
}

func apinexAllowedSlots(rule state.APINexRoutingRule, reference string) []string {
	if !rule.Enabled {
		return nil
	}
	var slots []string
	for slot, routes := range rule.Slots {
		if slices.Contains(routes, reference) {
			slots = append(slots, slot)
		}
	}
	return slots
}
func constrainAPINex(policy *Policy, rationale Rationale, rule state.APINexRoutingRule, candidates []Candidate) {
	effective := []state.ModelProfile{}
	for _, c := range candidates {
		effective = append(effective, state.ModelProfile{Reference: c.Reference, Mode: c.Mode, Status: c.Status})
	}
	for slot, allowed := range rule.Slots {
		routes := APINexRoutes(allowed, effective)
		if len(routes) > 0 {
			policy.Slots[slot] = SlotPolicy{Routes: routes}
		} else {
			delete(policy.Slots, slot)
		}
		for i := range rationale.Slots[slot] {
			a := &rationale.Slots[slot][i]
			a.Eligible = slices.Contains(routes, a.Reference)
			if a.Eligible {
				a.Reason = "APINex rule: ordered within health group"
			} else {
				a.Reason = "outside enabled APINex slot allowlist"
			}
		}
	}
}
