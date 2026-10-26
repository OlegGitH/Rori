// Package science defines research records and a strictly local reference harness.
// It never grants authority to run external tools or treats fixtures as findings.
package science

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
)

//go:embed schema.json
var files embed.FS

type Field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
	Kinds    []string `json:"kinds,omitempty"`
	Min      float64  `json:"min,omitempty"`
	Max      float64  `json:"max,omitempty"`
}
type Definition struct {
	Label    string   `json:"label"`
	Prefix   string   `json:"prefix"`
	Statuses []string `json:"statuses"`
	Fields   []Field  `json:"fields"`
}

func Schema() map[string]Definition {
	var out map[string]Definition
	raw, _ := files.ReadFile("schema.json")
	_ = json.Unmarshal(raw, &out)
	return out
}

var definitions = Schema()
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func UUID(value string) bool { return uuidPattern.MatchString(value) }
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func Text(data map[string]any, key string) string    { v, _ := data[key].(string); return v }
func Number(data map[string]any, key string) float64 { v, _ := data[key].(float64); return v }
func URL(value string) bool {
	u, e := url.Parse(value)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

type Reference struct {
	ID    string
	Kinds []string
}

func Validate(kind, title, status string, data map[string]any) ([]Reference, error) {
	def, ok := definitions[kind]
	if !ok || strings.TrimSpace(title) == "" || len(title) > 256 || !contains(def.Statuses, status) {
		return nil, errors.New("choose a valid record type, title and status")
	}
	encoded, e := json.Marshal(data)
	if e != nil || len(encoded) > 48000 {
		return nil, errors.New("research record exceeds 48 KiB")
	}
	allowed := map[string]Field{}
	for _, f := range def.Fields {
		allowed[f.Key] = f
	}
	for key := range data {
		if _, ok := allowed[key]; !ok {
			return nil, fmt.Errorf("unknown research field %s", key)
		}
	}
	refs := []Reference{}
	for _, f := range def.Fields {
		value, exists := data[f.Key]
		if !exists || value == nil || value == "" {
			if f.Required {
				return nil, fmt.Errorf("%s is required", f.Label)
			}
			continue
		}
		r, err := validateField(f, value)
		if err != nil {
			return nil, err
		}
		refs = append(refs, r...)
	}
	if len(refs) > 64 {
		return nil, errors.New("link at most 64 records")
	}
	for _, key := range []string{"novelty", "feasibility", "fit", "impact", "importance", "tractability", "confidence", "relevance"} {
		if v, ok := data[key]; ok && allowed[key].Type == "number" && v != nil && v != "" && strings.TrimSpace(Text(data, "assessment_rationale")) == "" {
			return nil, errors.New("scores require an assessment rationale; they are not measured scientific certainty")
		}
	}
	if kind == "study" && status == "publication_ready" && Text(data, "limitations") == "" {
		return nil, errors.New("publication readiness requires explicit study limitations")
	}
	if kind == "publication" && (status == "publication_ready" || status == "published" || status == "accepted") {
		if Text(data, "limitations") == "" || Text(data, "reproducibility") == "" {
			return nil, errors.New("publication readiness requires limitations and reproducibility evidence")
		}
		results, _ := data["results"].([]any)
		if len(results) == 0 {
			return nil, errors.New("link at least one result before publication readiness")
		}
		if status == "published" && Text(data, "doi") == "" && Text(data, "url") == "" {
			return nil, errors.New("published outputs require a permanent URL or DOI")
		}
	}
	if kind == "publication" && Text(data, "peer_reviewed") == "accepted" && Text(data, "review_evidence") == "" {
		return nil, errors.New("record an external review evidence URL; acceptance remains user-declared")
	}
	if kind == "milestone" && status == "completed" && Text(data, "completion_evidence") == "" {
		return nil, errors.New("completed milestones require recorded evidence")
	}
	if kind == "skill" && status == "assessed" && Text(data, "evidence") == "" {
		return nil, errors.New("skill assessments require supporting evidence")
	}
	return refs, nil
}
func validateField(f Field, value any) ([]Reference, error) {
	bad := func() ([]Reference, error) { return nil, fmt.Errorf("invalid %s", f.Label) }
	switch f.Type {
	case "number":
		v, ok := value.(float64)
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) || v < f.Min || v > f.Max {
			return bad()
		}
	case "list", "references":
		values, ok := value.([]any)
		if !ok || len(values) > 20 {
			return bad()
		}
		refs := []Reference{}
		for _, item := range values {
			v, ok := item.(string)
			if !ok || strings.TrimSpace(v) == "" || len(v) > 1000 {
				return bad()
			}
			if f.Type == "references" {
				if !UUID(v) {
					return bad()
				}
				refs = append(refs, Reference{v, f.Kinds})
			}
		}
		if f.Required && len(values) == 0 {
			return bad()
		}
		return refs, nil
	case "json":
		if _, ok := value.([]any); !ok {
			if _, ok := value.(map[string]any); !ok {
				return bad()
			}
		}
	default:
		v, ok := value.(string)
		if !ok || len(v) > 8000 || strings.TrimSpace(v) == "" {
			return bad()
		}
		if f.Type == "url" && !URL(v) {
			return bad()
		}
		if f.Type == "date" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return bad()
			}
		}
		if f.Type == "select" && !contains(f.Options, v) {
			return bad()
		}
		if f.Type == "reference" {
			if !UUID(v) {
				return bad()
			}
			return []Reference{{v, f.Kinds}}, nil
		}
	}
	return nil, nil
}

var Relations = map[string]bool{"related_to": true, "motivates": true, "addresses": true, "tests": true, "uses": true, "produces": true, "supports": true, "contradicts": true, "derived_from": true, "uncertain": true, "alternative_explanation": true, "limits": true, "cites": true}
var ConfirmatoryFields = []string{"question", "independent_variables", "dependent_variables", "controls", "confounders", "randomization", "sample_size", "models", "prompts", "environment", "tools", "failure_conditions", "analysis", "exclusion_rules", "stop_conditions", "expected_outcome", "falsification"}

func CanLock(data map[string]any) error {
	if Text(data, "mode") != "confirmatory" {
		return errors.New("only a confirmatory method can be locked")
	}
	for _, key := range ConfirmatoryFields {
		if strings.TrimSpace(Text(data, key)) == "" {
			return fmt.Errorf("complete %s before locking the confirmatory method", key)
		}
	}
	if fixture := Text(data, "fixture"); fixture != "" {
		seed, ok := data["seed"].(float64)
		if !ok || seed != math.Trunc(seed) || seed < 0 || seed > 1000000 {
			return errors.New("preregister an integer fixture seed")
		}
		failure := Text(data, "fixture_failure")
		if fixture == "authority-v1" && failure != "none" {
			return errors.New("preregister fixture failure as none for authority-v1")
		}
		if fixture == "reliability-v1" && !contains(FailureModes, failure) {
			return errors.New("preregister the reliability failure setting")
		}
	}
	return nil
}
