package cyberguard

import "regexp"

var secrets = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:password|passwd|api[_ -]?key|secret|token)[ \t]*[:=][ \t]*[^\s,;"\x27]{4,}`),
	regexp.MustCompile(`(?i)Bearer[ \t]+[A-Za-z0-9._~+/=-]{8,}`),
	regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{12,}|jv_(?:pat|svc|alien|col)_[A-Za-z0-9_-]{12,}|AKIA[A-Z0-9]{16})\b`),
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
}

func Redact(text string) string {
	for _, pattern := range secrets {
		text = pattern.ReplaceAllString(text, "[redacted credential]")
	}
	return text
}
func Sanitize(o ObservationInput) ObservationInput {
	original := Digest(o)
	copy := map[string]string{}
	for key, value := range o.Attributes {
		copy[key] = Redact(value)
	}
	copy["source_digest"] = original
	if Redact(o.SourceID) != o.SourceID {
		o.SourceID = Digest(o.SourceID)
	}
	o.Attributes = copy
	o.Summary = Redact(o.Summary)
	return o
}
