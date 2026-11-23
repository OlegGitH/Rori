package inbox

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// NormalizeTags creates a small, human-controlled vocabulary; tag text is not a
// folder path, model instruction or grant of authority.
func NormalizeTags(tags []string) ([]string, error) {
	if len(tags) > 12 {
		return nil, ErrInvalid
	}
	out := []string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.ToLower(strings.Join(strings.Fields(tag), " "))
		if tag == "" || len([]rune(tag)) > 40 {
			return nil, ErrInvalid
		}
		for _, r := range tag {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" -_", r) {
				return nil, ErrInvalid
			}
		}
		if !seen[tag] {
			out = append(out, tag)
			seen[tag] = true
		}
	}
	return out, nil
}

var tokenPattern = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{20,100}$`)

func ValidBotToken(value string) bool { return tokenPattern.MatchString(value) }
func MarkdownText(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = "    " + lines[i]
	}
	return strings.Join(lines, "\n") + "\n"
}
func MarkdownLabel(text string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "<", "&lt;", ">", "&gt;", "\n", " ", "\r", " ")
	return replacer.Replace(text)
}
func InvalidField(name string) error { return fmt.Errorf("%w: %s", ErrInvalid, name) }
