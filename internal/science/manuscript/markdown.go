// Package manuscript turns research articles into previews, LaTeX and export
// bundles. One Markdown parser serves the live preview and the LaTeX export,
// so what the author sees is what the PDF contains.
package manuscript

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Node is one element of a parsed Markdown article. Block nodes are heading,
// paragraph, list, item, quote, code, math, table, row, cell, figure and hr;
// inline nodes are text, em, strong, del, code, math, link, image, cite, ref,
// fnref and br.
type Node struct {
	Type     string   `json:"t"`
	Line     int      `json:"line,omitempty"`
	Level    int      `json:"level,omitempty"`
	Ordered  bool     `json:"ordered,omitempty"`
	Tight    bool     `json:"tight,omitempty"`
	Start    int      `json:"start,omitempty"`
	Task     string   `json:"task,omitempty"`
	Header   bool     `json:"header,omitempty"`
	Display  bool     `json:"display,omitempty"`
	Text     string   `json:"text,omitempty"`
	Lang     string   `json:"lang,omitempty"`
	URL      string   `json:"url,omitempty"`
	Title    string   `json:"title,omitempty"`
	Label    string   `json:"label,omitempty"`
	Number   string   `json:"number,omitempty"`
	Width    string   `json:"width,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	Prefix   string   `json:"prefix,omitempty"`
	Suffix   string   `json:"suffix,omitempty"`
	Align    []string `json:"align,omitempty"`
	Caption  []*Node  `json:"caption,omitempty"`
	Children []*Node  `json:"c,omitempty"`
}

type Diagnostic struct {
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type Heading struct {
	Level  int    `json:"level"`
	Text   string `json:"text"`
	Number string `json:"number"`
	Label  string `json:"label,omitempty"`
	Line   int    `json:"line"`
}

type Footnote struct {
	Label    string  `json:"label"`
	Number   int     `json:"number"`
	Children []*Node `json:"c"`
}

// Document is a parsed article with everything the editor and exporter need.
type Document struct {
	Blocks      []*Node      `json:"blocks"`
	Footnotes   []*Footnote  `json:"footnotes"`
	Outline     []Heading    `json:"outline"`
	Citations   []string     `json:"citations"`
	Files       []string     `json:"files"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Words       int          `json:"words"`
}

// Known lists the citation keys and project files an article may refer to.
// A nil map skips that check.
type Known struct {
	Keys  map[string]bool
	Files map[string]bool
}

type footDef struct {
	text string
	line int
}

type parser struct {
	defs       map[string]footDef
	diags      []Diagnostic
	htmlWarned bool
}

var (
	fenceOpen  = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})[ \t]*(.*?)[ \t]*$")
	atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	ruleLine   = regexp.MustCompile(`^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	quoteLine  = regexp.MustCompile(`^ {0,3}> ?`)
	listLine   = regexp.MustCompile(`^( {0,3})([-+*]|(\d{1,9})([.)]))([ \t]+|$)`)
	footLine   = regexp.MustCompile(`^ {0,3}\[\^([^\]\s]{1,64})\]:[ \t]?(.*)$`)
	tableDelim = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	captionRe  = regexp.MustCompile(`^ {0,3}(?:Table)?:[ \t]+(.+)$`)
	attrsRe    = regexp.MustCompile(`[ \t]*\{([^{}]*)\}[ \t]*$`)
	labelRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:-]{0,79}$`)
	widthRe    = regexp.MustCompile(`^(\d{1,3}(?:\.\d{1,2})?)(%|cm|mm|in|pt|em)$`)
	refPrefix  = regexp.MustCompile(`^(fig|tbl|eq|sec):[A-Za-z0-9_-]{1,64}`)
	citeItem   = regexp.MustCompile(`^\s*(.*?)@([A-Za-z0-9_][A-Za-z0-9_:.+/-]*)(.*)$`)
	htmlBlock  = regexp.MustCompile(`^</?[A-Za-z!]`)
	htmlInline = regexp.MustCompile(`^</?[A-Za-z][A-Za-z0-9-]*[\s/>]`)
	fnRef      = regexp.MustCompile(`^\[\^([^\]\s]{1,64})\]`)
	autolink   = regexp.MustCompile(`^<((?:https?|mailto):[^\s<>]{1,1000})>`)
	bareURL    = regexp.MustCompile(`^https?://[^\s<]+`)
	linkDest   = regexp.MustCompile(`^\(\s*(<[^<>\n]*>|[^\s()]*(?:\([^\s()]*\)[^\s()]*)*)(?:\s+"([^"]*)")?\s*\)`)
	imageAttrs = regexp.MustCompile(`^\{[^{}\n]*\}`)
)

// ParseMarkdown parses an article. It never fails: anything it does not
// understand becomes text, with a diagnostic where the author should look.
func ParseMarkdown(source string, known Known) *Document {
	p := &parser{defs: map[string]footDef{}}
	lines := splitLines(source)
	blocks := p.blocks(lines, 1)
	doc := &Document{Blocks: blocks, Footnotes: []*Footnote{}, Outline: []Heading{}, Citations: []string{}, Files: []string{}}
	p.resolve(doc, known)
	doc.Diagnostics = p.diags
	if doc.Diagnostics == nil {
		doc.Diagnostics = []Diagnostic{}
	}
	sort.SliceStable(doc.Diagnostics, func(i, j int) bool { return doc.Diagnostics[i].Line < doc.Diagnostics[j].Line })
	return doc
}

// ParseInline parses one line of inline Markdown, such as a title.
func ParseInline(source string) []*Node {
	p := &parser{defs: map[string]footDef{}}
	return p.inlines(strings.ReplaceAll(source, "\n", " "), 1)
}

func splitLines(source string) []string {
	source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(source, "\n")
	for i, line := range lines {
		lines[i] = expandTabs(line)
	}
	return lines
}

func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	col := 0
	leading := true
	for _, r := range line {
		if r == '\t' && leading {
			n := 4 - col%4
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		if r != ' ' {
			leading = false
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func (p *parser) warn(line int, severity, message string) {
	p.diags = append(p.diags, Diagnostic{Line: line, Severity: severity, Message: message})
}

// startsBlock reports whether line begins a block that interrupts a paragraph.
func startsBlock(line string) bool {
	if fenceOpen.MatchString(line) || atxHeading.MatchString(line) || ruleLine.MatchString(line) || quoteLine.MatchString(line) || footLine.MatchString(line) || mathOpens(line) {
		return true
	}
	if m := listLine.FindStringSubmatch(line); m != nil && !blank(line[len(m[0]):]) {
		return m[3] == "" || m[3] == "1"
	}
	return false
}

func mathOpens(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "$$") || indentOf(line) > 3 {
		return false
	}
	rest := t[2:]
	if i := strings.Index(rest, "$$"); i >= 0 {
		after := strings.TrimSpace(rest[i+2:])
		return after == "" || attrsRe.MatchString(after) && strings.HasPrefix(after, "{")
	}
	return true
}

func (p *parser) blocks(lines []string, first int) []*Node {
	out := []*Node{}
	for i := 0; i < len(lines); {
		line, at := lines[i], first+i
		if blank(line) {
			i++
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil && !(m[2][0] == '`' && strings.Contains(m[3], "`")) {
			node, n := p.fence(lines[i:], at, m)
			out = append(out, node)
			i += n
			continue
		}
		if mathOpens(line) {
			node, n := p.mathBlock(lines[i:], at)
			out = append(out, node)
			i += n
			continue
		}
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			text := strings.TrimSpace(m[2])
			if t := strings.TrimRight(text, "#"); t != text && (t == "" || strings.HasSuffix(t, " ")) {
				text = strings.TrimSpace(t)
			}
			text, attrs := splitAttrs(text)
			node := &Node{Type: "heading", Line: at, Level: len(m[1]), Children: p.inlines(text, at)}
			node.Label = p.label(attrs, at, "")
			out = append(out, node)
			i++
			continue
		}
		if ruleLine.MatchString(line) {
			out = append(out, &Node{Type: "hr", Line: at})
			i++
			continue
		}
		if quoteLine.MatchString(line) {
			j := i
			inner := []string{}
			for j < len(lines) {
				if quoteLine.MatchString(lines[j]) {
					inner = append(inner, quoteLine.ReplaceAllString(lines[j], ""))
				} else if j > i && !blank(lines[j]) && !blank(lines[j-1]) && !startsBlock(lines[j]) {
					inner = append(inner, lines[j])
				} else {
					break
				}
				j++
			}
			out = append(out, &Node{Type: "quote", Line: at, Children: p.blocks(inner, at)})
			i = j
			continue
		}
		if m := listLine.FindStringSubmatch(line); m != nil {
			node, n := p.list(lines[i:], at)
			out = append(out, node)
			i += n
			continue
		}
		if m := footLine.FindStringSubmatch(line); m != nil {
			text := []string{m[2]}
			j := i + 1
			for j < len(lines) && !blank(lines[j]) && (indentOf(lines[j]) >= 2 || !startsBlock(lines[j])) {
				text = append(text, strings.TrimSpace(lines[j]))
				j++
			}
			if _, seen := p.defs[m[1]]; seen {
				p.warn(at, "warning", "Footnote ["+m[1]+"] is defined twice; the first definition is used.")
			} else {
				p.defs[m[1]] = footDef{text: strings.Join(text, "\n"), line: at}
			}
			i = j
			continue
		}
		if i+1 < len(lines) && tableStarts(lines[i], lines[i+1]) {
			node, n := p.table(lines[i:], at)
			out = append(out, node)
			i += n
			continue
		}
		j := i + 1
		for j < len(lines) && !blank(lines[j]) && !startsBlock(lines[j]) && !(j+1 < len(lines) && tableStarts(lines[j], lines[j+1])) {
			j++
		}
		text := make([]string, 0, j-i)
		for _, l := range lines[i:j] {
			text = append(text, strings.TrimLeft(l, " "))
		}
		out = append(out, p.paragraph(strings.Join(text, "\n"), at))
		i = j
	}
	return out
}

func (p *parser) paragraph(text string, at int) *Node {
	text = strings.TrimRight(text, " ")
	if strings.HasPrefix(text, "<") && !p.htmlWarned && htmlBlock.MatchString(text) {
		p.htmlWarned = true
		p.warn(at, "warning", "HTML is shown as text. Use Markdown, math or a figure instead.")
	}
	nodes := p.inlines(text, at)
	if len(nodes) == 1 && nodes[0].Type == "image" {
		img := nodes[0]
		return &Node{Type: "figure", Line: at, URL: img.URL, Title: img.Title, Label: img.Label, Width: img.Width, Caption: img.Children}
	}
	return &Node{Type: "paragraph", Line: at, Children: nodes}
}

func (p *parser) fence(lines []string, at int, m []string) (*Node, int) {
	indent, marker := len(m[1]), m[2]
	lang := strings.Fields(m[3] + " ")
	node := &Node{Type: "code", Line: at}
	if len(lang) > 0 {
		node.Lang = strings.Trim(lang[0], "{}.")
	}
	body := []string{}
	closer := regexp.MustCompile("^ {0,3}" + regexp.QuoteMeta(string(marker[0])) + "{" + strconv.Itoa(len(marker)) + ",}[ \t]*$")
	for i := 1; i < len(lines); i++ {
		if closer.MatchString(lines[i]) {
			node.Text = strings.Join(body, "\n")
			return node, i + 1
		}
		l := lines[i]
		strip := min(indent, indentOf(l))
		body = append(body, l[strip:])
	}
	p.warn(at, "warning", "This code block is never closed; it runs to the end of the article.")
	node.Text = strings.Join(body, "\n")
	return node, len(lines)
}

func (p *parser) mathBlock(lines []string, at int) (*Node, int) {
	node := &Node{Type: "math", Line: at, Display: true}
	rest := strings.TrimSpace(lines[0])[2:]
	finish := func(content, after string, n int) (*Node, int) {
		node.Text = strings.TrimSpace(content)
		_, attrs := splitAttrs(strings.TrimSpace(after))
		node.Label = p.label(attrs, at, "eq")
		if node.Text == "" {
			p.warn(at, "warning", "This equation is empty.")
		}
		return node, n
	}
	if i := strings.Index(rest, "$$"); i >= 0 {
		return finish(rest[:i], rest[i+2:], 1)
	}
	body := []string{}
	if strings.TrimSpace(rest) != "" {
		body = append(body, rest)
	}
	for i := 1; i < len(lines); i++ {
		if j := strings.Index(lines[i], "$$"); j >= 0 {
			body = append(body, lines[i][:j])
			return finish(strings.Join(body, "\n"), lines[i][j+2:], i+1)
		}
		body = append(body, lines[i])
	}
	p.warn(at, "error", "This equation is never closed with $$.")
	return finish(strings.Join(body, "\n"), "", len(lines))
}

func (p *parser) list(lines []string, at int) (*Node, int) {
	first := listLine.FindStringSubmatch(lines[0])
	ordered := first[3] != ""
	kind := first[2]
	if ordered {
		kind = first[4]
	}
	node := &Node{Type: "list", Line: at, Ordered: ordered, Tight: true}
	if ordered {
		node.Start, _ = strconv.Atoi(first[3])
	}
	i := 0
	for i < len(lines) {
		m := listLine.FindStringSubmatch(lines[i])
		if m == nil || (m[3] != "") != ordered || (!ordered && m[2] != kind) || (ordered && m[4] != kind) || ruleLine.MatchString(lines[i]) {
			break
		}
		width, spaces := len(m[1])+len(m[2]), len(m[5])
		content := width + spaces
		if spaces == 0 || spaces > 4 {
			content = width + 1
		}
		itemLines := []string{after(lines[i], content)}
		j := i + 1
		for j < len(lines) {
			l := lines[j]
			if blank(l) {
				k := j
				for k < len(lines) && blank(lines[k]) {
					k++
				}
				if k < len(lines) && indentOf(lines[k]) >= content {
					node.Tight = false
					for ; j < k; j++ {
						itemLines = append(itemLines, "")
					}
					continue
				}
				break
			}
			if indentOf(l) >= content {
				itemLines = append(itemLines, l[content:])
				j++
				continue
			}
			if !blank(lines[j-1]) && !startsBlock(l) && listLine.FindStringSubmatch(l) == nil {
				itemLines = append(itemLines, strings.TrimLeft(l, " "))
				j++
				continue
			}
			break
		}
		item := &Node{Type: "item", Line: at + i}
		if t := itemLines[0]; strings.HasPrefix(t, "[ ] ") || strings.HasPrefix(t, "[x] ") || strings.HasPrefix(t, "[X] ") {
			item.Task = "open"
			if t[1] != ' ' {
				item.Task = "done"
			}
			itemLines[0] = t[4:]
		}
		item.Children = p.blocks(itemLines, at+i)
		node.Children = append(node.Children, item)
		i = j
		k := i
		for k < len(lines) && blank(lines[k]) {
			k++
		}
		if k >= len(lines) {
			break
		}
		if n := listLine.FindStringSubmatch(lines[k]); n == nil || indentOf(lines[k]) > 3 {
			break
		}
		if k > i {
			node.Tight = false
		}
		i = k
	}
	return node, i
}

func after(line string, n int) string {
	if len(line) <= n {
		return strings.TrimLeft(line[min(len(line), n):], " ")
	}
	return line[n:]
}

func tableStarts(head, delim string) bool {
	if !strings.Contains(head, "|") || !tableDelim.MatchString(delim) || !strings.Contains(delim, "-") {
		return false
	}
	cells := splitRow(delim)
	if len(cells) == 1 && !strings.Contains(delim, "|") {
		return false
	}
	return len(splitRow(head)) == len(cells)
}

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = line[:len(line)-1]
	}
	cells := []string{}
	var b strings.Builder
	ticks := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && i+1 < len(line) && line[i+1] == '|':
			b.WriteByte('|')
			i++
		case c == '`':
			ticks ^= 1
			b.WriteByte(c)
		case c == '|' && ticks == 0:
			cells = append(cells, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}
	return append(cells, strings.TrimSpace(b.String()))
}

func (p *parser) table(lines []string, at int) (*Node, int) {
	head := splitRow(lines[0])
	node := &Node{Type: "table", Line: at}
	for _, cell := range splitRow(lines[1]) {
		align := ""
		switch {
		case strings.HasPrefix(cell, ":") && strings.HasSuffix(cell, ":"):
			align = "center"
		case strings.HasSuffix(cell, ":"):
			align = "right"
		case strings.HasPrefix(cell, ":"):
			align = "left"
		}
		node.Align = append(node.Align, align)
	}
	row := func(cells []string, line int, header bool) *Node {
		r := &Node{Type: "row", Line: line, Header: header}
		for c := range head {
			text := ""
			if c < len(cells) {
				text = cells[c]
			}
			r.Children = append(r.Children, &Node{Type: "cell", Children: p.inlines(text, line)})
		}
		return r
	}
	node.Children = append(node.Children, row(head, at, true))
	i := 2
	for i < len(lines) && !blank(lines[i]) && !startsBlock(lines[i]) && !captionRe.MatchString(lines[i]) {
		node.Children = append(node.Children, row(splitRow(lines[i]), at+i, false))
		i++
	}
	j := i
	if j < len(lines) && blank(lines[j]) {
		j++
	}
	if j < len(lines) {
		if m := captionRe.FindStringSubmatch(lines[j]); m != nil {
			text, attrs := splitAttrs(m[1])
			node.Caption = p.inlines(text, at+j)
			node.Label = p.label(attrs, at+j, "tbl")
			i = j + 1
		}
	}
	return node, i
}

// splitAttrs separates a trailing pandoc attribute block such as {#fig:x width=50%}.
func splitAttrs(text string) (string, map[string]string) {
	m := attrsRe.FindStringSubmatchIndex(text)
	if m == nil {
		return text, nil
	}
	attrs := map[string]string{}
	for _, field := range strings.Fields(text[m[2]:m[3]]) {
		switch {
		case strings.HasPrefix(field, "#"):
			attrs["id"] = field[1:]
		case strings.Contains(field, "="):
			k, v, _ := strings.Cut(field, "=")
			attrs[strings.ToLower(k)] = strings.Trim(v, `"'`)
		}
	}
	if len(attrs) == 0 {
		return text, nil
	}
	return strings.TrimRight(text[:m[0]], " "), attrs
}

func (p *parser) label(attrs map[string]string, at int, prefix string) string {
	id := attrs["id"]
	if id == "" {
		return ""
	}
	if !labelRe.MatchString(id) || (prefix != "" && !strings.HasPrefix(id, prefix+":")) {
		want := "a letter followed by letters, digits, :, _ or -"
		if prefix != "" {
			want = "the form " + prefix + ":name"
		}
		p.warn(at, "warning", "Label {#"+id+"} is ignored; use "+want+".")
		return ""
	}
	return id
}

func width(attrs map[string]string) string {
	w := attrs["width"]
	if w != "" && widthRe.MatchString(w) {
		return w
	}
	return ""
}

// ---- inline parsing ----

type piece struct {
	node        *Node
	delim       byte
	count, orig int
	open, close bool
}

func isPunct(r rune) bool { return r != 0 && (unicode.IsPunct(r) || unicode.IsSymbol(r)) }
func isSpace(r rune) bool { return r == 0 || unicode.IsSpace(r) }

func (p *parser) inlines(s string, line int) []*Node {
	pieces := []piece{}
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			pieces = append(pieces, piece{node: &Node{Type: "text", Text: text.String()}})
			text.Reset()
		}
	}
	add := func(n *Node) { flush(); pieces = append(pieces, piece{node: n}) }
	prevRune := func(i int) rune {
		if i == 0 {
			return 0
		}
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		return r
	}
	nextRune := func(i int) rune {
		if i >= len(s) {
			return 0
		}
		r, _ := utf8.DecodeRuneInString(s[i:])
		return r
	}
	lineAt := func(i int) int { return line + strings.Count(s[:i], "\n") }
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] == '\n':
			add(&Node{Type: "br"})
			i += 2
			continue
		case c == '\\' && i+1 < len(s) && s[i+1] < 128 && isPunct(rune(s[i+1])):
			text.WriteByte(s[i+1])
			i += 2
			continue
		case c == '`':
			n := run(s, i, '`')
			if end := closingRun(s, i+n, '`', n); end >= 0 {
				code := strings.ReplaceAll(s[i+n:end], "\n", " ")
				if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
					code = code[1 : len(code)-1]
				}
				add(&Node{Type: "code", Text: code})
				i = end + n
				continue
			}
			text.WriteString(s[i : i+n])
			i += n
			continue
		case c == '$':
			if node, n := inlineMath(s, i); node != nil {
				add(node)
				i += n
				continue
			}
		case c == '*' || c == '_' || c == '~':
			n := run(s, i, c)
			if c == '~' && n != 2 {
				text.WriteString(s[i : i+n])
				i += n
				continue
			}
			before, next := prevRune(i), nextRune(i+n)
			left := !isSpace(next) && (!isPunct(next) || isSpace(before) || isPunct(before))
			right := !isSpace(before) && (!isPunct(before) || isSpace(next) || isPunct(next))
			open, close := left, right
			if c == '_' {
				open = left && (!right || isPunct(before))
				close = right && (!left || isPunct(next))
			}
			flush()
			pieces = append(pieces, piece{delim: c, count: n, orig: n, open: open, close: close})
			i += n
			continue
		case c == '!' && i+1 < len(s) && s[i+1] == '[':
			if node, n := p.link(s, i+1, true, lineAt(i)); node != nil {
				add(node)
				i += 1 + n
				continue
			}
		case c == '[':
			if m := fnRef.FindStringSubmatch(s[i:]); m != nil {
				add(&Node{Type: "fnref", Label: m[1], Line: lineAt(i)})
				i += len(m[0])
				continue
			}
			if node, n := p.link(s, i, false, lineAt(i)); node != nil {
				add(node)
				i += n
				continue
			}
		case c == '<':
			if m := autolink.FindStringSubmatch(s[i:]); m != nil {
				add(&Node{Type: "link", URL: m[1], Children: []*Node{{Type: "text", Text: strings.TrimPrefix(m[1], "mailto:")}}})
				i += len(m[0])
				continue
			}
			if !p.htmlWarned && htmlInline.MatchString(s[i:]) {
				p.htmlWarned = true
				p.warn(lineAt(i), "warning", "HTML is shown as text. Use Markdown, math or a figure instead.")
			}
		case c == '@':
			if b := prevRune(i); !unicode.IsLetter(b) && !unicode.IsDigit(b) {
				if m := refPrefix.FindString(s[i+1:]); m != "" {
					add(&Node{Type: "ref", Label: m, Line: lineAt(i)})
					i += 1 + len(m)
					continue
				}
			}
		case c == 'h':
			if b := prevRune(i); !unicode.IsLetter(b) && !unicode.IsDigit(b) {
				if m := bareURL.FindString(s[i:]); m != "" {
					u := trimURL(m)
					if len(u) > len("https://") {
						add(&Node{Type: "link", URL: u, Children: []*Node{{Type: "text", Text: u}}})
						i += len(u)
						continue
					}
				}
			}
		case c == '\n':
			t := text.String()
			trimmed := strings.TrimRight(t, " ")
			if len(t)-len(trimmed) >= 2 {
				text.Reset()
				text.WriteString(trimmed)
				add(&Node{Type: "br"})
			} else {
				text.Reset()
				text.WriteString(trimmed)
				text.WriteByte('\n')
			}
			i++
			continue
		}
		text.WriteByte(c)
		i++
	}
	flush()
	return emphasis(pieces)
}

func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// closingRun finds a run of exactly n copies of c at or after i.
func closingRun(s string, i int, c byte, n int) int {
	for i < len(s) {
		j := strings.IndexByte(s[i:], c)
		if j < 0 {
			return -1
		}
		j += i
		k := run(s, j, c)
		if k == n {
			return j
		}
		i = j + k
	}
	return -1
}

// inlineMath follows pandoc: the opening $ is followed by a non-space and the
// next unescaped $ closes it only when preceded by a non-space and not
// followed by a digit; otherwise the opening $ is plain text.
func inlineMath(s string, i int) (*Node, int) {
	if strings.HasPrefix(s[i:], "$$") {
		if end := strings.Index(s[i+2:], "$$"); end > 0 {
			return &Node{Type: "math", Display: true, Text: strings.TrimSpace(s[i+2 : i+2+end])}, end + 4
		}
		return nil, 0
	}
	if i+1 >= len(s) || s[i+1] == ' ' || s[i+1] == '\n' || s[i+1] == '$' {
		return nil, 0
	}
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '$':
			if s[j-1] == ' ' || s[j-1] == '\n' || (j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9') {
				return nil, 0
			}
			return &Node{Type: "math", Text: s[i+1 : j]}, j - i + 1
		}
	}
	return nil, 0
}

func trimURL(u string) string {
	for len(u) > 0 {
		last := u[len(u)-1]
		if strings.IndexByte(".,:;!?*_~'\"", last) >= 0 {
			u = u[:len(u)-1]
			continue
		}
		if last == ')' && strings.Count(u, "(") < strings.Count(u, ")") {
			u = u[:len(u)-1]
			continue
		}
		break
	}
	return u
}

// matchBracket returns the index of the ] closing the [ at i, honoring
// nesting, escapes and code spans.
func matchBracket(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '`':
			n := run(s, j, '`')
			if end := closingRun(s, j+n, '`', n); end >= 0 {
				j = end + n - 1
			} else {
				j += n - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

func (p *parser) link(s string, i int, image bool, line int) (*Node, int) {
	end := matchBracket(s, i)
	if end < 0 {
		return nil, 0
	}
	label := s[i+1 : end]
	rest := s[end+1:]
	if strings.HasPrefix(rest, "(") {
		m := linkDest.FindStringSubmatch(rest)
		if m != nil {
			dest := strings.Trim(m[1], "<>")
			node := &Node{Type: "link", URL: dest, Title: m[2], Line: line}
			n := end + 1 - i + len(m[0])
			if image {
				node.Type = "image"
				if a := imageAttrs.FindString(s[i+n:]); a != "" {
					_, attrs := splitAttrs(a)
					node.Label = p.label(attrs, line, "fig")
					node.Width = width(attrs)
					if attrs["width"] != "" && node.Width == "" {
						p.warn(line, "warning", "Figure width must look like 60% or 8cm.")
					}
					n += len(a)
				}
			}
			node.Children = p.inlines(label, line)
			return node, n
		}
	}
	if !image {
		if nodes := citation(label, line); nodes != nil {
			if len(nodes) == 1 {
				return nodes[0], end + 1 - i
			}
			return &Node{Type: "span", Children: nodes}, end + 1 - i
		}
	}
	return nil, 0
}

// citation parses [@a; see @b, p. 3]. Items with a cross-reference prefix
// become refs. It returns nil when the brackets hold no citation.
func citation(label string, line int) []*Node {
	if !strings.Contains(label, "@") {
		return nil
	}
	cite := &Node{Type: "cite", Line: line}
	out := []*Node{}
	for _, item := range strings.Split(label, ";") {
		m := citeItem.FindStringSubmatch(item)
		if m == nil || (m[1] != "" && !strings.HasSuffix(m[1], " ") && !strings.HasSuffix(m[1], "-")) {
			return nil
		}
		key := strings.TrimRight(m[2], ".:/+-")
		suffix := m[2][len(key):] + m[3]
		if refPrefix.MatchString(key) && refPrefix.FindString(key) == key {
			out = append(out, &Node{Type: "ref", Label: key, Line: line})
			continue
		}
		if strings.TrimSpace(suffix) != "" && !strings.HasPrefix(strings.TrimSpace(suffix), ",") {
			return nil
		}
		if len(cite.Keys) == 0 {
			cite.Prefix = strings.TrimSpace(strings.TrimSuffix(m[1], "-"))
		}
		if s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(suffix), ",")); s != "" {
			cite.Suffix = s
		}
		cite.Keys = append(cite.Keys, key)
	}
	if len(cite.Keys) > 0 {
		out = append([]*Node{cite}, out...)
	}
	return out
}

// emphasis pairs delimiter runs following the CommonMark rules closely enough
// for prose: flanking, the rule of three, and strong before emphasis.
func emphasis(pieces []piece) []*Node {
	for ci := 0; ci < len(pieces); ci++ {
		c := pieces[ci]
		if c.node != nil || !c.close || c.count == 0 {
			continue
		}
		oi := -1
		for k := ci - 1; k >= 0; k-- {
			o := pieces[k]
			if o.node != nil || o.delim != c.delim || !o.open || o.count == 0 {
				continue
			}
			if c.delim == '~' && (o.count != 2 || c.count != 2) {
				continue
			}
			if c.delim != '~' && (o.close || c.open) && (o.orig+c.orig)%3 == 0 && !(o.orig%3 == 0 && c.orig%3 == 0) {
				continue
			}
			oi = k
			break
		}
		if oi < 0 {
			continue
		}
		use, kind := 1, "em"
		if c.delim == '~' {
			use, kind = 2, "del"
		} else if c.count >= 2 && pieces[oi].count >= 2 {
			use, kind = 2, "strong"
		}
		node := &Node{Type: kind, Children: flatten(pieces[oi+1 : ci])}
		pieces[oi].count -= use
		pieces[ci].count -= use
		rebuilt := make([]piece, 0, len(pieces))
		rebuilt = append(rebuilt, pieces[:oi+1]...)
		rebuilt = append(rebuilt, piece{node: node})
		rebuilt = append(rebuilt, pieces[ci:]...)
		pieces = rebuilt
		ci = oi + 1
	}
	return flatten(pieces)
}

func flatten(pieces []piece) []*Node {
	out := []*Node{}
	push := func(n *Node) {
		if n.Type == "text" && len(out) > 0 && out[len(out)-1].Type == "text" {
			out[len(out)-1].Text += n.Text
			return
		}
		if n.Type == "text" && n.Text == "" {
			return
		}
		out = append(out, n)
	}
	for _, pc := range pieces {
		if pc.node != nil {
			if pc.node.Type == "text" {
				push(&Node{Type: "text", Text: pc.node.Text})
			} else {
				push(pc.node)
			}
			continue
		}
		if pc.count > 0 {
			push(&Node{Type: "text", Text: strings.Repeat(string(pc.delim), pc.count)})
		}
	}
	return out
}

// ---- resolution: numbering, references, files and checks ----

type target struct {
	kind, number string
}

func (p *parser) resolve(doc *Document, known Known) {
	labels := map[string]target{}
	counters := [7]int{}
	figures, tables, equations := 0, 0, 0
	define := func(label, kind, number string, line int) {
		if label == "" {
			return
		}
		if _, dup := labels[label]; dup {
			p.warn(line, "error", "Label {#"+label+"} is used more than once.")
			return
		}
		labels[label] = target{kind, number}
	}
	var number func(nodes []*Node)
	number = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Type {
			case "heading":
				counters[n.Level]++
				for l := n.Level + 1; l < len(counters); l++ {
					counters[l] = 0
				}
				parts := []string{}
				for l := 1; l <= n.Level; l++ {
					parts = append(parts, strconv.Itoa(counters[l]))
				}
				if n.Level <= 3 {
					n.Number = strings.Join(parts, ".")
				}
				define(n.Label, "Section", n.Number, n.Line)
				doc.Outline = append(doc.Outline, Heading{Level: n.Level, Text: plain(n.Children), Number: n.Number, Label: n.Label, Line: n.Line})
			case "figure":
				if len(n.Caption) > 0 {
					figures++
					n.Number = strconv.Itoa(figures)
				} else if n.Label != "" {
					p.warn(n.Line, "warning", "A figure needs a caption (the image text) to be numbered and referenced.")
				}
				define(n.Label, "Figure", n.Number, n.Line)
			case "table":
				if len(n.Caption) > 0 {
					tables++
					n.Number = strconv.Itoa(tables)
				}
				define(n.Label, "Table", n.Number, n.Line)
			case "math":
				if n.Label != "" {
					equations++
					n.Number = strconv.Itoa(equations)
					define(n.Label, "Equation", n.Number, n.Line)
				}
			}
			number(n.Children)
		}
	}
	number(doc.Blocks)

	cited := map[string]bool{}
	files := map[string]bool{}
	notes := map[string]*Footnote{}
	var visit func(nodes []*Node, line int)
	visit = func(nodes []*Node, line int) {
		for _, n := range nodes {
			if n.Line > 0 {
				line = n.Line
			}
			switch n.Type {
			case "cite":
				for _, k := range n.Keys {
					if !cited[k] {
						cited[k] = true
						doc.Citations = append(doc.Citations, k)
					}
					if known.Keys != nil && !known.Keys[k] {
						p.warn(line, "error", "Unknown citation @"+k+". Add it to the bibliography or fix the key.")
					}
				}
			case "ref":
				if t, ok := labels[n.Label]; ok {
					n.Text, n.Number = t.kind, t.number
					if t.number == "" {
						p.warn(line, "warning", "@"+n.Label+" points at an unnumbered "+strings.ToLower(t.kind)+".")
					}
				} else {
					p.warn(line, "error", "Unknown reference @"+n.Label+".")
				}
			case "fnref":
				if f, ok := notes[n.Label]; ok {
					n.Number = strconv.Itoa(f.Number)
				} else if def, ok := p.defs[n.Label]; ok {
					f := &Footnote{Label: n.Label, Number: len(doc.Footnotes) + 1}
					notes[n.Label] = f
					doc.Footnotes = append(doc.Footnotes, f)
					n.Number = strconv.Itoa(f.Number)
					f.Children = p.inlines(def.text, def.line)
					visit(f.Children, def.line)
				} else {
					p.warn(line, "error", "Footnote [^"+n.Label+"] has no definition.")
				}
			case "figure", "image":
				if path, ok := projectPath(n.URL); ok {
					if !files[path] {
						files[path] = true
						doc.Files = append(doc.Files, path)
					}
					if known.Files != nil && !known.Files[path] {
						p.warn(line, "error", "File "+path+" is not in the project files. Upload it on the Files page.")
					}
				} else if !externalURL(n.URL) {
					p.warn(line, "error", "Image "+n.URL+" must be a project file path such as figures/plot.png.")
				} else {
					p.warn(line, "warning", "Remote image "+n.URL+" is shown in the preview only; upload it to include it in exports.")
				}
			case "link":
				if !externalURL(n.URL) && !strings.HasPrefix(n.URL, "#") {
					if _, ok := projectPath(n.URL); !ok {
						p.warn(line, "warning", "Link "+n.URL+" is kept as text; links must start with https://, http:// or mailto:.")
					}
				}
			case "text":
				doc.Words += len(strings.Fields(n.Text))
			}
			visit(n.Caption, line)
			visit(n.Children, line)
		}
	}
	visit(doc.Blocks, 1)
	for label, def := range p.defs {
		if notes[label] == nil {
			p.warn(def.line, "warning", "Footnote [^"+label+"] is never referenced.")
		}
	}
}

func plain(nodes []*Node) string {
	var b strings.Builder
	var walk func([]*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Type {
			case "text", "code":
				b.WriteString(n.Text)
			case "math":
				b.WriteString(n.Text)
			case "br":
				b.WriteByte(' ')
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return strings.Join(strings.Fields(b.String()), " ")
}

func externalURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "mailto:")
}

var pathRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}(/[A-Za-z0-9_][A-Za-z0-9._-]{0,99}){0,7}$`)

// ValidPath reports whether path is a project file path: relative segments of
// letters, digits, dot, dash and underscore, none starting with a dot.
func ValidPath(path string) bool {
	if len(path) > 200 || !pathRe.MatchString(path) || strings.Contains(path, "..") {
		return false
	}
	base := path[strings.LastIndexByte(path, '/')+1:]
	return !strings.EqualFold(base, "latexmkrc") && !strings.EqualFold(base, "texmf.cnf")
}

func projectPath(u string) (string, bool) {
	u = strings.TrimPrefix(u, "./")
	return u, ValidPath(u)
}
