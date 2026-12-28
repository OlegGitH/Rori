// Package steward learns how model routes perform and turns that knowledge
// into a routing policy. Learning is statistics over saved outcomes (success,
// critic scores, latency, tokens, cost); it spends no model tokens except for
// tiny probes of routes that recently failed.
package steward

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
)

var (
	Roles = []string{"jarvis", "research", "engineering", "critic"}
	Tiers = []string{"quick", "standard", "hard"}
)

// tolerance is how far below the best estimated quality a cheaper route may
// be and still be chosen. Hard work buys quality; quick work buys economy.
var tolerance = map[string]float64{"quick": 1.5, "standard": 0.75, "hard": 0.3}

const (
	priorWeight      = 3.0 // pseudo-observations behind the quality prior
	successPrior     = 0.9
	successWeight    = 4.0
	minExploreSample = 5
	maxSlotRoutes    = 5
	maxExplore       = 3
	exploreCostRatio = 3.0
)

// SlotKey names a routing slot: one role at one complexity tier.
func SlotKey(role, tier string) string { return role + "/" + tier }

// Defaults are the operator-configured routes per slot, primary first. They
// seed the quality prior so the steward departs from them only on evidence.
type Defaults map[string][]string

type SlotPolicy struct {
	Routes  []string `json:"routes"`
	Explore []string `json:"explore,omitempty"`
}

// Policy maps slots to ranked routes: the first is the primary, the rest are
// fallbacks in order.
type Policy struct {
	Slots map[string]SlotPolicy `json:"slots"`
}

// Candidate is a route the steward may rank.
type Candidate struct {
	Reference     string
	Price         modelcatalog.Price
	Priced        bool
	FunctionTools bool
	Mode          string
	Status        string
	AllowedSlots  []string
}

// Assessment explains one route's standing in one slot.
type Assessment struct {
	Reference      string  `json:"reference"`
	Quality        float64 `json:"quality"`
	Scored         int     `json:"scored"`
	Samples        int     `json:"samples"`
	SuccessRate    float64 `json:"success_rate"`
	CostPerCallUSD float64 `json:"cost_per_call_usd"`
	Priced         bool    `json:"priced"`
	LatencyMS      float64 `json:"latency_ms"`
	Status         string  `json:"status"`
	Eligible       bool    `json:"eligible"`
	Reason         string  `json:"reason,omitempty"`
}

type Rationale struct {
	Slots map[string][]Assessment `json:"slots"`
}

// typical token profile of one call when a route has too few observations.
var typicalCall = map[string][2]float64{
	"jarvis": {12000, 1500}, "research": {8000, 2500}, "engineering": {10000, 3000}, "critic": {12000, 1500},
}

type pooled struct{ state.RouteOutcome }

func (p *pooled) add(o state.RouteOutcome) {
	p.Attempts += o.Attempts
	p.Completed += o.Completed
	p.InputTokens += o.InputTokens
	p.OutputTokens += o.OutputTokens
	p.Jobs += o.Jobs
	p.JobsCompleted += o.JobsCompleted
	p.Scored += o.Scored
	p.ScoreSum += o.ScoreSum
	if o.Completed > 0 {
		p.LatencyMS = (p.LatencyMS*float64(p.Completed-o.Completed) + o.LatencyMS*float64(o.Completed)) / float64(p.Completed)
	}
}

// Plan ranks the candidates for every slot. For each slot it estimates
// quality (critic scores and success, shrunk toward a prior) and cost per call
// (observed tokens times price), then chooses as primary the cheapest route
// whose quality is within the tier's tolerance of the best. A route marked
// preferred wins wherever it is eligible; a disabled route is never used.
func Plan(candidates []Candidate, outcomes []state.RouteOutcome, defaults Defaults) (Policy, Rationale) {
	slot := map[string]state.RouteOutcome{}
	role := map[string]*pooled{}
	roleTypical := map[string]*pooled{}
	for _, o := range outcomes {
		slot[o.Reference+"|"+SlotKey(o.Role, o.Tier)] = o
		key := o.Reference + "|" + o.Role
		if role[key] == nil {
			role[key] = &pooled{}
		}
		role[key].add(o)
		if roleTypical[o.Role] == nil {
			roleTypical[o.Role] = &pooled{}
		}
		roleTypical[o.Role].add(o)
	}
	policy := Policy{Slots: map[string]SlotPolicy{}}
	rationale := Rationale{Slots: map[string][]Assessment{}}
	for _, r := range Roles {
		for _, tier := range Tiers {
			key := SlotKey(r, tier)
			assessments := make([]Assessment, 0, len(candidates))
			for _, c := range candidates {
				assessments = append(assessments, assess(c, r, tier, slot[c.Reference+"|"+key], role[c.Reference+"|"+r], roleTypical[r], defaults[key]))
			}
			slices.SortFunc(assessments, func(a, b Assessment) int {
				return cmp.Or(cmp.Compare(b.Quality, a.Quality), cmp.Compare(a.CostPerCallUSD, b.CostPerCallUSD), cmp.Compare(a.Reference, b.Reference))
			})
			if slotPolicy, ok := choose(assessments, candidates, tier); ok {
				policy.Slots[key] = slotPolicy
			}
			rationale.Slots[key] = assessments
		}
	}
	return policy, rationale
}

func assess(c Candidate, role, tier string, own state.RouteOutcome, pooledRole, typical *pooled, defaults []string) Assessment {
	a := Assessment{Reference: c.Reference, Priced: c.Priced, Status: c.Status, Eligible: true}
	// Borrow strength from the same route's other tiers until this tier has
	// its own evidence.
	evidence := own
	if own.Scored < 3 && pooledRole != nil {
		evidence = pooledRole.RouteOutcome
	}
	prior := 7.0
	scoredRole := role == "research" || role == "engineering"
	if scoredRole {
		prior = 6.5
	}
	if index := slices.Index(defaults, c.Reference); index == 0 {
		prior += 0.5
	} else if index > 0 {
		prior += 0.25
	}
	mean := prior
	if scoredRole {
		mean = (evidence.ScoreSum + priorWeight*prior) / (float64(evidence.Scored) + priorWeight)
		a.Scored = evidence.Scored
	}
	successes, trials := float64(evidence.Completed), float64(evidence.Attempts)
	if scoredRole && evidence.Jobs > 0 {
		successes, trials = float64(evidence.JobsCompleted), float64(evidence.Jobs)
	}
	a.Samples = int(trials)
	a.SuccessRate = (successes + successWeight*successPrior) / (trials + successWeight)
	a.Quality = round(math.Min(10, mean*a.SuccessRate/successPrior), 2)
	a.LatencyMS = round(evidence.LatencyMS, 0)

	input, output := typicalCall[role][0], typicalCall[role][1]
	// Observed token profiles replace the typical one only when tokens were
	// actually reported; a route's own profile captures its verbosity.
	if typical != nil && typical.Completed >= 5 && typical.InputTokens+typical.OutputTokens > 0 {
		input, output = float64(typical.InputTokens)/float64(typical.Completed), float64(typical.OutputTokens)/float64(typical.Completed)
	}
	if evidence.Completed >= 5 && evidence.InputTokens+evidence.OutputTokens > 0 {
		input, output = float64(evidence.InputTokens)/float64(evidence.Completed), float64(evidence.OutputTokens)/float64(evidence.Completed)
	}
	a.CostPerCallUSD = round(c.Price.Cost(int64(input), int64(output)), 6)

	switch {
	case strings.HasPrefix(c.Reference, "apinex::") && !slices.Contains(c.AllowedSlots, SlotKey(role, tier)):
		a.Eligible, a.Reason = false, "APINex requires an enabled slot-specific routing rule"
	case c.Mode == "disabled":
		a.Eligible, a.Reason = false, "disabled by operator"
	case c.Status == "unavailable":
		a.Eligible, a.Reason = false, "no credential for this provider"
	case role == "jarvis" && !c.FunctionTools:
		a.Eligible, a.Reason = false, "the executive requires function tools"
	}
	return a
}

// choose builds a slot's ranked routes from assessments sorted by quality.
func choose(assessments []Assessment, candidates []Candidate, tier string) (SlotPolicy, bool) {
	mode := map[string]string{}
	for _, c := range candidates {
		mode[c.Reference] = c.Mode
	}
	var primary *Assessment
	ready := []*Assessment{}
	for i := range assessments {
		a := &assessments[i]
		if a.Eligible && (a.Status == "available" || a.Status == "unknown") {
			ready = append(ready, a)
		}
	}
	for _, a := range ready {
		if mode[a.Reference] == "preferred" {
			primary = a
			break
		}
	}
	if primary == nil && len(ready) > 0 {
		floor := ready[0].Quality - tolerance[tier]
		for _, a := range ready {
			if a.Quality >= floor && (primary == nil || a.CostPerCallUSD < primary.CostPerCallUSD) {
				primary = a
			}
		}
	}
	if primary == nil {
		// Nothing is healthy: keep the best degraded or exhausted routes in
		// order so failover and parking still have a chain.
		for i := range assessments {
			if assessments[i].Eligible {
				primary = &assessments[i]
				break
			}
		}
		if primary == nil {
			return SlotPolicy{}, false
		}
	}
	primary.Reason = "primary"
	policy := SlotPolicy{Routes: []string{primary.Reference}}
	var standby []string
	for i := range assessments {
		a := &assessments[i]
		if !a.Eligible || a == primary {
			continue
		}
		if a.Status == "exhausted" {
			a.Reason = "standby: quota exhausted"
			standby = append(standby, a.Reference)
			continue
		}
		if len(policy.Routes) < maxSlotRoutes {
			a.Reason = "fallback"
			policy.Routes = append(policy.Routes, a.Reference)
		}
	}
	for _, reference := range standby {
		if len(policy.Routes) < maxSlotRoutes {
			policy.Routes = append(policy.Routes, reference)
		}
	}
	if tier != "hard" {
		explore := []*Assessment{}
		for _, a := range ready {
			if a != primary && a.Samples < minExploreSample && a.CostPerCallUSD <= exploreCostRatio*math.Max(primary.CostPerCallUSD, 1e-6) {
				explore = append(explore, a)
			}
		}
		slices.SortFunc(explore, func(a, b *Assessment) int {
			return cmp.Or(cmp.Compare(a.Samples, b.Samples), cmp.Compare(a.CostPerCallUSD, b.CostPerCallUSD), cmp.Compare(a.Reference, b.Reference))
		})
		for _, a := range explore[:min(len(explore), maxExplore)] {
			policy.Explore = append(policy.Explore, a.Reference)
		}
	}
	return policy, true
}

// Choose returns a slot's routes for one run. A deterministic share of runs
// (rate, seeded by the run's key) promotes an under-sampled route so the
// steward keeps learning; hard work never explores.
func Choose(policy Policy, role, tier, seed string, rate float64) (routes []string, explored string) {
	slot, ok := policy.Slots[SlotKey(role, tier)]
	if !ok || len(slot.Routes) == 0 {
		return nil, ""
	}
	routes = append([]string(nil), slot.Routes...)
	if rate <= 0 || tier == "hard" || len(slot.Explore) == 0 {
		return routes, ""
	}
	digest := sha256.Sum256([]byte(seed + "/" + role))
	draw := binary.BigEndian.Uint64(digest[:8])
	if float64(draw%10_000)/10_000 >= rate {
		return routes, ""
	}
	explored = slot.Explore[draw/10_000%uint64(len(slot.Explore))]
	ordered := []string{explored}
	for _, reference := range routes {
		if reference != explored {
			ordered = append(ordered, reference)
		}
	}
	return ordered, explored
}

// Status derives a route's health from recent attempts and the latest probe.
func Status(outcomes []state.RouteOutcome, probeAt *time.Time, probeOK *bool, now time.Time) (string, string) {
	var attempts, recent, failures int
	var lastQuota, lastSuccess *time.Time
	for _, o := range outcomes {
		attempts += o.Attempts
		recent += o.RecentAttempts
		failures += o.RecentFailures
		lastQuota = later(lastQuota, o.LastQuotaAt)
		lastSuccess = later(lastSuccess, o.LastSuccessAt)
	}
	probed := probeAt != nil && probeOK != nil
	if probed && *probeOK && (lastQuota == nil || probeAt.After(*lastQuota)) && (failures == 0 || probeAt.After(now.Add(-time.Hour))) {
		return "available", "probe succeeded " + probeAt.UTC().Format(time.RFC3339)
	}
	if probed && !*probeOK && probeAt.After(now.Add(-30*time.Minute)) {
		return "exhausted", "probe failed " + probeAt.UTC().Format(time.RFC3339)
	}
	if lastQuota != nil && lastQuota.After(now.Add(-30*time.Minute)) && (lastSuccess == nil || lastSuccess.Before(*lastQuota)) {
		return "exhausted", "quota or credits exhausted at " + lastQuota.UTC().Format(time.RFC3339)
	}
	if recent >= 3 && failures*2 >= recent {
		return "degraded", fmt.Sprintf("%d of %d attempts failed in the last hour", failures, recent)
	}
	if attempts == 0 && !probed {
		return "unknown", "no observations yet"
	}
	return "available", ""
}

func later(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

func round(value float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(value*scale) / scale
}
