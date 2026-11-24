package manuscript

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Entry is one bibliography entry. Field values keep their BibTeX text,
// including braces that protect capitalization.
type Entry struct {
	Key    string            `json:"cite_key"`
	Type   string            `json:"entry_type"`
	Fields map[string]string `json:"fields"`
}

// EntryTypes are the BibTeX and biblatex types the lab accepts.
var EntryTypes = map[string]bool{"article": true, "book": true, "booklet": true, "inbook": true, "incollection": true, "inproceedings": true, "conference": true, "manual": true, "mastersthesis": true, "misc": true, "phdthesis": true, "proceedings": true, "techreport": true, "unpublished": true, "online": true, "software": true, "dataset": true, "report": true, "thesis": true}

var (
	citeKeyRe   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_:.+/-]{0,79}$`)
	fieldNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	doiRe       = regexp.MustCompile(`^10\.\d{4,9}/[^\s]{1,200}$`)
	orcidRe     = regexp.MustCompile(`^\d{4}-\d{4}-\d{4}-\d{3}[\dX]$`)
)

// ValidKey reports whether key can be cited as [@key] and \cite{key}.
func ValidKey(key string) bool {
	return citeKeyRe.MatchString(key) && !strings.ContainsAny(key[len(key)-1:], ".:/+-")
}

// Validate checks an entry before it is saved.
func (e Entry) Validate() error {
	if !ValidKey(e.Key) {
		return errors.New("cite key must be 1-80 letters, digits or _:.+/- and end with a letter or digit")
	}
	if !EntryTypes[e.Type] {
		return fmt.Errorf("unsupported entry type %q", e.Type)
	}
	if len(e.Fields) == 0 || len(e.Fields) > 40 {
		return errors.New("an entry needs 1-40 fields")
	}
	for name, value := range e.Fields {
		if !fieldNameRe.MatchString(name) {
			return fmt.Errorf("invalid field name %q", name)
		}
		if len(value) > 4000 || strings.TrimSpace(value) == "" {
			return fmt.Errorf("field %s must hold 1-4000 characters", name)
		}
		if !balanced(value) {
			return fmt.Errorf("field %s has unbalanced braces", name)
		}
	}
	if strings.TrimSpace(e.Fields["title"]) == "" {
		return errors.New("an entry needs a title")
	}
	if doi := e.Fields["doi"]; doi != "" {
		if _, ok := NormalizeDOI(doi); !ok {
			return errors.New("doi must look like 10.1234/abc")
		}
	}
	return nil
}

func balanced(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

var fieldOrder = []string{"author", "editor", "title", "journal", "booktitle", "series", "edition", "volume", "number", "pages", "chapter", "publisher", "organization", "institution", "school", "address", "month", "year", "date", "doi", "url", "urldate", "eprint", "archiveprefix", "primaryclass", "isbn", "issn", "note"}

// BibTeX writes the entry in a stable field order, so equal entries hash equally.
func (e Entry) BibTeX() string {
	names := make([]string, 0, len(e.Fields))
	for name := range e.Fields {
		names = append(names, name)
	}
	rank := func(n string) int {
		for i, f := range fieldOrder {
			if f == n {
				return i
			}
		}
		return len(fieldOrder)
	}
	sort.Slice(names, func(i, j int) bool {
		ri, rj := rank(names[i]), rank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	var b strings.Builder
	fmt.Fprintf(&b, "@%s{%s,\n", e.Type, e.Key)
	for _, name := range names {
		fmt.Fprintf(&b, "  %s = {%s},\n", name, strings.TrimSpace(e.Fields[name]))
	}
	b.WriteString("}\n")
	return b.String()
}

// Problem is a BibTeX entry that could not be imported.
type Problem struct {
	Line    int    `json:"line"`
	Key     string `json:"cite_key,omitempty"`
	Message string `json:"message"`
}

var months = map[string]string{"jan": "January", "feb": "February", "mar": "March", "apr": "April", "may": "May", "jun": "June", "jul": "July", "aug": "August", "sep": "September", "oct": "October", "nov": "November", "dec": "December"}

// ParseBibTeX reads entries, @string macros and month names. Comments and
// @preamble are skipped. Entries that fail validation are reported, not kept.
func ParseBibTeX(source string) ([]Entry, []Problem) {
	entries, problems := []Entry{}, []Problem{}
	macros := map[string]string{}
	for k, v := range months {
		macros[k] = v
	}
	s := source
	line := func(i int) int { return 1 + strings.Count(source[:i], "\n") }
	for i := 0; i < len(s); {
		at := strings.IndexByte(s[i:], '@')
		if at < 0 {
			break
		}
		i += at
		start := i
		j := i + 1
		for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j]))) {
			j++
		}
		kind := strings.ToLower(s[i+1 : j])
		for j < len(s) && unicode.IsSpace(rune(s[j])) {
			j++
		}
		if j >= len(s) || (s[j] != '{' && s[j] != '(') {
			i = j
			continue
		}
		closeChar := byte('}')
		if s[j] == '(' {
			closeChar = ')'
		}
		end := matchEntry(s, j, closeChar)
		if end < 0 {
			problems = append(problems, Problem{Line: line(start), Message: "entry is never closed"})
			break
		}
		body := s[j+1 : end]
		i = end + 1
		switch kind {
		case "comment", "preamble":
			continue
		case "string":
			fields, err := parseFields(body, macros)
			if err != nil {
				problems = append(problems, Problem{Line: line(start), Message: err.Error()})
			}
			for k, v := range fields {
				macros[k] = v
			}
			continue
		}
		comma := strings.IndexByte(body, ',')
		if comma < 0 {
			problems = append(problems, Problem{Line: line(start), Message: "entry has no cite key"})
			continue
		}
		e := Entry{Key: strings.TrimSpace(body[:comma]), Type: kind}
		fields, err := parseFields(body[comma+1:], macros)
		if err != nil {
			problems = append(problems, Problem{Line: line(start), Key: e.Key, Message: err.Error()})
			continue
		}
		e.Fields = fields
		if doi := e.Fields["doi"]; doi != "" {
			if normal, ok := NormalizeDOI(doi); ok {
				e.Fields["doi"] = normal
			}
		}
		if err := e.Validate(); err != nil {
			problems = append(problems, Problem{Line: line(start), Key: e.Key, Message: err.Error()})
			continue
		}
		entries = append(entries, e)
	}
	return entries, problems
}

func matchEntry(s string, open int, closeChar byte) int {
	depth := 0
	inQuote := false
	for i := open; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case c == '"' && depth == 1:
			inQuote = !inQuote
		case c == '{' || (c == '(' && i == open):
			depth++
		case c == '}' || (c == closeChar && closeChar == ')' && !inQuote && depth == 1):
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseFields(body string, macros map[string]string) (map[string]string, error) {
	fields := map[string]string{}
	i := 0
	skip := func() {
		for i < len(body) && (unicode.IsSpace(rune(body[i])) || body[i] == ',') {
			i++
		}
	}
	for {
		skip()
		if i >= len(body) {
			return fields, nil
		}
		j := i
		for j < len(body) && body[j] != '=' && !unicode.IsSpace(rune(body[j])) {
			j++
		}
		name := strings.ToLower(body[i:j])
		i = j
		for i < len(body) && unicode.IsSpace(rune(body[i])) {
			i++
		}
		if i >= len(body) || body[i] != '=' {
			return fields, fmt.Errorf("field %q has no value", name)
		}
		i++
		var value strings.Builder
		for {
			for i < len(body) && unicode.IsSpace(rune(body[i])) {
				i++
			}
			if i >= len(body) {
				return fields, fmt.Errorf("field %q has no value", name)
			}
			switch body[i] {
			case '{':
				end := braceEnd(body, i)
				if end < 0 {
					return fields, fmt.Errorf("field %q has unbalanced braces", name)
				}
				value.WriteString(body[i+1 : end])
				i = end + 1
			case '"':
				end := quoteEnd(body, i)
				if end < 0 {
					return fields, fmt.Errorf("field %q has an unclosed quote", name)
				}
				value.WriteString(body[i+1 : end])
				i = end + 1
			default:
				j := i
				for j < len(body) && body[j] != ',' && body[j] != '#' && !unicode.IsSpace(rune(body[j])) {
					j++
				}
				word := body[i:j]
				if m, ok := macros[strings.ToLower(word)]; ok {
					value.WriteString(m)
				} else {
					value.WriteString(word)
				}
				i = j
			}
			for i < len(body) && unicode.IsSpace(rune(body[i])) {
				i++
			}
			if i < len(body) && body[i] == '#' {
				i++
				continue
			}
			break
		}
		if name != "" {
			fields[name] = strings.Join(strings.Fields(value.String()), " ")
		}
	}
}

func braceEnd(s string, i int) int {
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func quoteEnd(s string, i int) int {
	depth := 0
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '{':
			depth++
		case '}':
			depth--
		case '"':
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// ---- display helpers ----

var accentMap = map[string]map[byte]string{
	`"`: {'a': "ä", 'e': "ë", 'i': "ï", 'o': "ö", 'u': "ü", 'y': "ÿ", 'A': "Ä", 'E': "Ë", 'I': "Ï", 'O': "Ö", 'U': "Ü"},
	`'`: {'a': "á", 'e': "é", 'i': "í", 'o': "ó", 'u': "ú", 'y': "ý", 'c': "ć", 'n': "ń", 's': "ś", 'z': "ź", 'A': "Á", 'E': "É", 'I': "Í", 'O': "Ó", 'U': "Ú", 'C': "Ć", 'S': "Ś", 'Z': "Ź"},
	"`": {'a': "à", 'e': "è", 'i': "ì", 'o': "ò", 'u': "ù", 'A': "À", 'E': "È"},
	`^`: {'a': "â", 'e': "ê", 'i': "î", 'o': "ô", 'u': "û", 'A': "Â", 'E': "Ê", 'O': "Ô"},
	`~`: {'a': "ã", 'n': "ñ", 'o': "õ", 'A': "Ã", 'N': "Ñ", 'O': "Õ"},
	`c`: {'c': "ç", 'C': "Ç", 's': "ş"},
	`v`: {'c': "č", 's': "š", 'z': "ž", 'r': "ř", 'e': "ě", 'C': "Č", 'S': "Š", 'Z': "Ž"},
}

var (
	accentRe  = regexp.MustCompile(`\\(["'` + "`" + `^~cv])\s*\{?\\?([A-Za-z])\}?`)
	symbolRe  = regexp.MustCompile(`\\(ss|o|O|aa|AA|ae|AE|l|L|i)\b\s*`)
	commandRe = regexp.MustCompile(`\\[A-Za-z]+\s*`)
)

var symbols = map[string]string{"ss": "ß", "o": "ø", "O": "Ø", "aa": "å", "AA": "Å", "ae": "æ", "AE": "Æ", "l": "ł", "L": "Ł", "i": "ı"}

// Plain turns a BibTeX value into readable text: accents become Unicode,
// braces and other commands are dropped.
func Plain(value string) string {
	value = accentRe.ReplaceAllStringFunc(value, func(m string) string {
		parts := accentRe.FindStringSubmatch(m)
		if s, ok := accentMap[parts[1]][parts[2][0]]; ok {
			return s
		}
		return parts[2]
	})
	value = symbolRe.ReplaceAllStringFunc(value, func(m string) string {
		return symbols[strings.TrimSpace(strings.TrimPrefix(m, `\`))]
	})
	value = strings.NewReplacer(`\&`, "&", `\%`, "%", `\$`, "$", `\_`, "_", `\#`, "#", "~", " ", "--", "–").Replace(value)
	value = commandRe.ReplaceAllString(value, "")
	value = strings.NewReplacer("{", "", "}", "").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

// Surnames returns the family names in a BibTeX author list.
func Surnames(authors string) []string {
	out := []string{}
	for _, name := range splitAuthors(authors) {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if strings.EqualFold(name, "others") {
			out = append(out, "others")
			continue
		}
		if comma := strings.IndexByte(name, ','); comma >= 0 {
			out = append(out, Plain(name[:comma]))
			continue
		}
		if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
			out = append(out, Plain(name))
			continue
		}
		words := strings.Fields(name)
		last := len(words) - 1
		for last > 0 && strings.HasPrefix(words[last-1], "{") && !strings.HasSuffix(words[last-1], "}") {
			last--
		}
		surname := strings.Join(words[last:], " ")
		for k := last - 1; k >= 0 && len(words[k]) > 0 && unicode.IsLower(rune(words[k][0])); k-- {
			surname = words[k] + " " + surname
		}
		out = append(out, Plain(surname))
	}
	return out
}

func splitAuthors(s string) []string {
	parts := []string{}
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth == 0 && i+5 <= len(s) && strings.EqualFold(s[i:i+5], " and ") {
			parts = append(parts, s[start:i])
			start = i + 5
			i += 4
		}
	}
	return append(parts, s[start:])
}

// Short is the author-year label the preview shows, matching natbib round.
func (e Entry) Short() string {
	names := Surnames(e.Fields["author"])
	if len(names) == 0 {
		names = Surnames(e.Fields["editor"])
	}
	who := ""
	switch {
	case len(names) == 0:
		who = Plain(e.Fields["title"])
		if runes := []rune(who); len(runes) > 40 {
			who = string(runes[:37]) + "…"
		}
	case len(names) == 1:
		who = names[0]
	case len(names) == 2 && names[1] != "others":
		who = names[0] + " and " + names[1]
	default:
		who = names[0] + " et al."
	}
	year := e.Fields["year"]
	if d := e.Fields["date"]; year == "" && len(d) >= 4 && strings.Trim(d[:4], "0123456789") == "" {
		year = d[:4]
	}
	if year == "" {
		year = "n.d."
	}
	return who + ", " + Plain(year)
}

// NormalizeDOI accepts a bare DOI, doi: prefix or doi.org URL.
func NormalizeDOI(value string) (string, bool) {
	v := strings.TrimSpace(value)
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi:", "DOI:", "doi.org/"} {
		if strings.HasPrefix(strings.ToLower(v), strings.ToLower(prefix)) {
			v = v[len(prefix):]
			break
		}
	}
	return v, doiRe.MatchString(v)
}

// ValidORCID checks the ISO 7064 11,2 checksum of an ORCID iD.
func ValidORCID(id string) bool {
	if !orcidRe.MatchString(id) {
		return false
	}
	digits := strings.ReplaceAll(id, "-", "")
	total := 0
	for _, c := range digits[:15] {
		total = (total + int(c-'0')) * 2
	}
	check := (12 - total%11) % 11
	want := byte('0' + check)
	if check == 10 {
		want = 'X'
	}
	return digits[15] == want
}
