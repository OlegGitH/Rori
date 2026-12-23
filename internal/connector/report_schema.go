package connector

const (
	maxReportSummary   = 24000
	maxReportNextSteps = 12000
	maxReportItems     = 20
	maxReportItem      = 1000
)

// reportSchema constrains model output before the existing strict decoder runs.
// Validation remains mandatory for all clients, including those without schema support.
func reportSchema() map[string]any {
	item := map[string]any{"type": "string", "maxLength": maxReportItem}
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"status", "summary", "next_steps", "tests", "artifacts"},
		"properties": map[string]any{
			"status":     map[string]any{"type": "string", "enum": []string{"completed", "checkpoint", "blocked"}},
			"summary":    map[string]any{"type": "string", "minLength": 1, "maxLength": maxReportSummary},
			"next_steps": map[string]any{"type": "string", "maxLength": maxReportNextSteps},
			"tests":      map[string]any{"type": "array", "maxItems": maxReportItems, "items": item},
			"artifacts":  map[string]any{"type": "array", "maxItems": maxReportItems, "items": item},
		},
	}
}
