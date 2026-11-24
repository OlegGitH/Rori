package manuscript

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"paro/internal/science"
)

func find(nodes []*Node, kind string) []*Node {
	out := []*Node{}
	var walk func([]*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Type == kind {
				out = append(out, n)
			}
			walk(n.Caption)
			walk(n.Children)
		}
	}
	walk(nodes)
	return out
}

func messages(doc *Document) string {
	parts := []string{}
	for _, d := range doc.Diagnostics {
		parts = append(parts, d.Severity+":"+d.Message)
	}
	return strings.Join(parts, "\n")
}

func TestMarkdownStructureNumberingAndReferences(t *testing.T) {
	src := "# Intro {#sec:intro}\n\nText with *em*, **strong**, ***both***, ~~gone~~ and snake_case_name.\n\n## Detail\n\nSee @sec:intro, @fig:plot, @tbl:main and @eq:ols.\n\n" +
		"![A plot.](figures/plot.png){#fig:plot width=60%}\n\n$$\nE = mc^2\n$$ {#eq:ols}\n\n| a | b |\n|:--|--:|\n| 1 | 2 |\n\nTable: Numbers. {#tbl:main}\n"
	doc := ParseMarkdown(src, Known{Keys: map[string]bool{}, Files: map[string]bool{"figures/plot.png": true}})
	if len(doc.Diagnostics) != 0 {
		t.Fatal(messages(doc))
	}
	if len(doc.Outline) != 2 || doc.Outline[0].Number != "1" || doc.Outline[1].Number != "1.1" || doc.Outline[0].Label != "sec:intro" {
		t.Fatalf("outline %+v", doc.Outline)
	}
	para := doc.Blocks[1]
	kinds := []string{}
	for _, n := range para.Children {
		kinds = append(kinds, n.Type)
	}
	if got := strings.Join(kinds, ","); got != "text,em,text,strong,text,em,text,del,text" {
		t.Fatal("inline structure", got)
	}
	if para.Children[5].Children[0].Type != "strong" {
		t.Fatal("triple emphasis should nest strong inside em, as CommonMark does")
	}
	if !strings.Contains(para.Children[len(para.Children)-1].Text, "snake_case_name") {
		t.Fatal("intraword underscores must stay text")
	}
	refs := find(doc.Blocks, "ref")
	want := map[string]string{"sec:intro": "Section 1", "fig:plot": "Figure 1", "tbl:main": "Table 1", "eq:ols": "Equation 1"}
	for _, r := range refs {
		if want[r.Label] != r.Text+" "+r.Number {
			t.Fatalf("ref %s resolved to %s %s", r.Label, r.Text, r.Number)
		}
	}
	fig := find(doc.Blocks, "figure")[0]
	if fig.Width != "60%" || fig.Label != "fig:plot" || plain(fig.Caption) != "A plot." {
		t.Fatalf("figure %+v", fig)
	}
	table := find(doc.Blocks, "table")[0]
	if strings.Join(table.Align, ",") != "left,right" || len(table.Children) != 2 || !table.Children[0].Header {
		t.Fatalf("table %+v", table)
	}
	if doc.Files[0] != "figures/plot.png" {
		t.Fatal("files", doc.Files)
	}
}

func TestMarkdownCitationsMathAndEdgeCases(t *testing.T) {
	src := "Prices of $5 and $10 stay text, but $x_1 + y_1$ is math and `a*b*c` is code.\n" +
		"Cite [@smith2020; see @doe2021, p. 3] and [-@lee2019]. Mail [me at a@b.com] is not a citation.\n" +
		"Visit https://example.org/path). And <https://rori.dev>.\n"
	doc := ParseMarkdown(src, Known{Keys: map[string]bool{"smith2020": true, "doe2021": true}})
	maths := find(doc.Blocks, "math")
	if len(maths) != 1 || maths[0].Text != "x_1 + y_1" {
		t.Fatalf("math %+v", maths)
	}
	if code := find(doc.Blocks, "code"); len(code) != 1 || code[0].Text != "a*b*c" {
		t.Fatal("code span", code)
	}
	cites := find(doc.Blocks, "cite")
	if len(cites) != 2 || strings.Join(cites[0].Keys, ",") != "smith2020,doe2021" || cites[0].Suffix != "p. 3" || cites[1].Keys[0] != "lee2019" {
		t.Fatalf("cites %+v %+v", cites[0], cites[1])
	}
	if !strings.Contains(messages(doc), "Unknown citation @lee2019") {
		t.Fatal("missing unknown-key diagnostic", messages(doc))
	}
	links := find(doc.Blocks, "link")
	if len(links) != 2 || links[0].URL != "https://example.org/path" || links[1].URL != "https://rori.dev" {
		t.Fatalf("links %+v", links)
	}
	if strings.Join(doc.Citations, ",") != "smith2020,doe2021,lee2019" {
		t.Fatal("citation order", doc.Citations)
	}
}

func TestMarkdownListsFootnotesAndDiagnostics(t *testing.T) {
	src := "- [x] done\n- [ ] open\n  - nested\n\n1. first\n2. second\n\nA claim.[^n]\n\n[^n]: The footnote with $a$.\n\n```go\nfunc main() {}\n"
	doc := ParseMarkdown(src, Known{})
	lists := find(doc.Blocks, "list")
	if len(lists) != 3 || lists[0].Children[0].Task != "done" || lists[0].Children[1].Task != "open" || !lists[2].Ordered {
		t.Fatalf("lists %d", len(lists))
	}
	if len(find(lists[0].Children[1].Children, "list")) != 1 {
		t.Fatal("nested list missing")
	}
	if len(doc.Footnotes) != 1 || doc.Footnotes[0].Number != 1 || len(find(doc.Footnotes[0].Children, "math")) != 1 {
		t.Fatalf("footnotes %+v", doc.Footnotes)
	}
	code := find(doc.Blocks, "code")
	if len(code) != 1 || code[0].Lang != "go" || !strings.Contains(messages(doc), "never closed") {
		t.Fatal("unclosed fence", messages(doc))
	}
	bad := ParseMarkdown("![x](../../etc/passwd)\n\nSee @fig:none.[^missing]\n", Known{})
	for _, want := range []string{"must be a project file path", "Unknown reference @fig:none", "has no definition"} {
		if !strings.Contains(messages(bad), want) {
			t.Fatal("missing diagnostic", want, messages(bad))
		}
	}
	if _, err := json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
}

func TestMarkdownToLaTeXEscapesEverythingButMath(t *testing.T) {
	src := "# Results {#sec:r}\n\nText \\input{/etc/passwd} & 50% #1 _x_ $\\alpha^2$ [@a, p. 2] @fig:f.[^n]\n\n" +
		"![Cap $x$.](figures/f.png){#fig:f width=50%}\n\n```\n\\end{verbatim}\\input{x}\n```\n\n[^n]: Note.\n"
	doc := ParseMarkdown(src, Known{})
	tex := MarkdownToLaTeX(doc, Meta{Title: "A *study*", Authors: []Author{{Name: "Ada L.", Affiliation: "Lab & Co", ORCID: "0000-0002-1825-0097"}}, Abstract: "Short $y$.", Keywords: []string{"agents"}})
	for _, want := range []string{
		`\section{Results}\label{sec:r}`,
		`Text \textbackslash{}input\{/etc/passwd\} \& 50\% \#1 \emph{x} \(\alpha^2\) \citep[][p. 2]{a} Figure~\ref{fig:f}.\footnote{Note.}`,
		`\includegraphics[width=0.5\linewidth]{figures/f.png}`, `\caption{Cap \(x\).}\label{fig:f}`,
		`\title{A \emph{study}}`, `Lab \& Co`, `\begin{abstract}` + "\nShort \\(y\\).", `\bibliography{references}`,
	} {
		if !strings.Contains(tex, want) {
			t.Fatalf("missing %q in\n%s", want, tex)
		}
	}
	if strings.Contains(tex, "\\begin{verbatim}\n\\end{verbatim}\\input") {
		t.Fatal("code escaped its verbatim environment")
	}
}

func TestScanLaTeX(t *testing.T) {
	src := "\\documentclass{article}\n\\begin{document}\n\\section{Intro}\n% \\cite{commented}\n\\citep[see][]{a, b}\\includegraphics[width=1cm]{figures/plot}\n\\input{sections/methods}\n\\immediate\\write18{rm -rf /}\n\\subsection*{Aside}\n\\bibliography{references}\n\\end{document}\n"
	doc := ScanLaTeX(src, Known{Keys: map[string]bool{"a": true}, Files: map[string]bool{"figures/plot.pdf": true, "sections/methods.tex": true}})
	if strings.Join(doc.Citations, ",") != "a,b" || strings.Join(doc.Files, ",") != "figures/plot.pdf,sections/methods.tex" {
		t.Fatal("scan", doc.Citations, doc.Files)
	}
	if len(doc.Outline) != 2 || doc.Outline[0].Number != "1" || doc.Outline[1].Number != "" {
		t.Fatalf("outline %+v", doc.Outline)
	}
	m := messages(doc)
	if !strings.Contains(m, "Unknown citation b") || !strings.Contains(m, "shell escape") || strings.Contains(m, "commented") {
		t.Fatal(m)
	}
	if !strings.Contains(messages(ScanLaTeX("Just text", Known{})), `\begin{document}`) {
		t.Fatal("missing document check")
	}
}

func TestBibTeXRoundTripAndLabels(t *testing.T) {
	src := `@string{jai = "Journal of " # "AI"}
@comment{ignored @article{x,title={no}} }
@article{smith2020,
  author = {Smith, John and M{\"u}ller, Anna and others},
  title = {{Agents} that {\'e}rr},
  journal = jai, year = 2020, month = mar,
  doi = {https://doi.org/10.1000/XYZ.1}
}
@book(lee2019, author = "Lee, Kim", title = "Book {"}quoted{"}", year = {2019})
@misc{bad key, title={x}}
@article{noTitle, year=2020}
`
	entries, problems := ParseBibTeX(src)
	if len(entries) != 2 || len(problems) != 2 {
		t.Fatalf("entries %+v problems %+v", entries, problems)
	}
	e := entries[0]
	if e.Fields["journal"] != "Journal of AI" || e.Fields["month"] != "March" || e.Fields["doi"] != "10.1000/XYZ.1" || e.Fields["year"] != "2020" {
		t.Fatalf("fields %+v", e.Fields)
	}
	if e.Short() != "Smith et al., 2020" || entries[1].Short() != "Lee, 2019" {
		t.Fatal(e.Short(), entries[1].Short())
	}
	if Plain(e.Fields["title"]) != "Agents that érr" || Surnames(e.Fields["author"])[1] != "Müller" {
		t.Fatal(Plain(e.Fields["title"]), Surnames(e.Fields["author"]))
	}
	again, p2 := ParseBibTeX(e.BibTeX())
	if len(p2) != 0 || again[0].BibTeX() != e.BibTeX() {
		t.Fatal("round trip", e.BibTeX(), again)
	}
	if !strings.HasPrefix(e.BibTeX(), "@article{smith2020,\n  author = ") {
		t.Fatal("field order", e.BibTeX())
	}
	if (Entry{Key: "k", Type: "misc", Fields: map[string]string{"title": "x}"}}).Validate() == nil {
		t.Fatal("unbalanced braces accepted")
	}
	if ValidKey("key.") || !ValidKey("doe:2021a") {
		t.Fatal("key rules")
	}
}

func TestIdentifiers(t *testing.T) {
	for _, id := range []string{"0000-0002-1825-0097", "0000-0001-5109-3700", "0000-0002-1694-233X"} {
		if !ValidORCID(id) {
			t.Fatal("valid ORCID rejected", id)
		}
	}
	if ValidORCID("0000-0002-1825-0098") || ValidORCID("0000000218250097") {
		t.Fatal("invalid ORCID accepted")
	}
	if d, ok := NormalizeDOI("doi:10.48550/arXiv.2301.00001"); !ok || d != "10.48550/arXiv.2301.00001" {
		t.Fatal(d, ok)
	}
	if _, ok := NormalizeDOI("11.1/x"); ok {
		t.Fatal("bad DOI accepted")
	}
	for path, ok := range map[string]bool{"figures/a.png": true, "a": true, ".latexmkrc": false, "x/latexmkrc": false, "../a": false, "/abs": false, "a//b": false, "a/.hidden": false, "with space.png": false} {
		if ValidPath(path) != ok {
			t.Fatal("path rule", path)
		}
	}
}

func TestZipIsDeterministic(t *testing.T) {
	files := []File{{"b.txt", []byte("b")}, {"a/x.txt", []byte("a")}}
	when := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	one, err := Zip(files, when)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := Zip([]File{files[1], files[0]}, when)
	if !bytes.Equal(one, two) || SHA256(one) != SHA256(two) {
		t.Fatal("zip bytes depend on input order")
	}
	if _, err := Zip([]File{{"a", nil}, {"a", nil}}, when); err == nil {
		t.Fatal("duplicate path accepted")
	}
}

func fakeBuilder(t *testing.T, script string) Builder {
	t.Helper()
	if !science.ProcessContainmentSupported {
		t.Skip("process containment unsupported")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "latexmk")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	b, ok := FindBuilder(func(k string) string {
		if k == "RORI_SCIENCE_LATEX" {
			return path
		}
		return ""
	}, func(string) (string, error) { return "", errors.New("none") })
	if !ok || b.Kind != "latexmk" {
		t.Fatal("fake builder not found")
	}
	return b
}

func TestBuilderSandboxEnvironment(t *testing.T) {
	b := fakeBuilder(t, `[ "$shell_escape" = f ] && [ "$openin_any" = p ] && [ "$openout_any" = p ] || exit 3
[ "$SOURCE_DATE_EPOCH" = 1795435200 ] || exit 4
[ "$1" = -norc ] && [ "$2" = -pdfxe ] || exit 5
[ -f main.tex ] && [ -f figures/a.png ] || exit 6
case "$HOME" in "$PWD"*|*rori-science-tex-*) ;; *) exit 7;; esac
[ -z "$RORI_SECRET" ] || exit 8
printf '%%PDF-1.5 fake' > main.pdf; echo "This is a log" > main.log
`)
	t.Setenv("RORI_SECRET", "leak")
	files := []File{{"main.tex", []byte(`\documentclass{article}`)}, {"figures/a.png", []byte("png")}}
	res, err := b.Build(context.Background(), files, "xelatex", time.Unix(1795435200, 0))
	if err != nil || string(res.PDF) != "%PDF-1.5 fake" || !strings.Contains(res.Log, "This is a log") {
		t.Fatalf("build %v %q %q", err, res.PDF, res.Log)
	}
	if _, err := b.Build(context.Background(), []File{{"../escape", nil}}, "pdflatex", time.Now()); err == nil {
		t.Fatal("escaping build path accepted")
	}
}

func TestBuilderFailureAndTimeout(t *testing.T) {
	fail := fakeBuilder(t, "echo '! Undefined control sequence.' > main.log; exit 1\n")
	res, err := fail.Build(context.Background(), []File{{"main.tex", nil}}, "pdflatex", time.Now())
	if !errors.Is(err, ErrBuildFailed) || !strings.Contains(res.Log, "Undefined control sequence") {
		t.Fatal(err, res.Log)
	}
	slow := fakeBuilder(t, "sleep 30\n")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := slow.Build(ctx, []File{{"main.tex", nil}}, "pdflatex", time.Now()); !errors.Is(err, ErrBuildFailed) || time.Since(started) > 5*time.Second {
		t.Fatal("timeout", err, time.Since(started))
	}
	if _, ok := FindBuilder(func(k string) string {
		if k == "RORI_SCIENCE_LATEX" {
			return "off"
		}
		return ""
	}, nil); ok {
		t.Fatal("off still builds")
	}
	if _, ok := FindBuilder(func(k string) string {
		if k == "RORI_SCIENCE_LATEX" {
			return "latexmk"
		}
		return ""
	}, nil); ok {
		t.Fatal("relative builder path accepted")
	}
}

func TestScanLaTeXReadsOnlyCitationCommandsAsCitations(t *testing.T) {
	src := "\\documentclass{article}\n\\citestyle{plain}\\citetext{see below}\n\\begin{document}\n\\citet{a}\\Citep{b}\\parencite[p.~2]{c}\\footcite{d}\\nocite{*}\n" +
		// apacite, and biblatex multicites with global and per-key notes
		"\\citeA{e}\\citeNP{f}\\cites[p.~1][]{g}{h, i}\\parencites(see)()[2]{j}[3]{k} \\excited{x}\n\\end{document}\n"
	known := map[string]bool{}
	for _, k := range strings.Split("a,b,c,d,e,f,g,h,i,j,k", ",") {
		known[k] = true
	}
	doc := ScanLaTeX(src, Known{Keys: known})
	if strings.Join(doc.Citations, ",") != "a,b,c,d,e,f,g,h,i,j,k" {
		t.Fatal("citations", doc.Citations)
	}
	if m := messages(doc); strings.Contains(m, "Unknown citation") {
		t.Fatal("a non-citation command was read as a citation:", m)
	}
}

func TestShortLabelKeepsValidUTF8(t *testing.T) {
	e := Entry{Key: "k", Type: "misc", Fields: map[string]string{"title": "Über die Möglichkeit der Erkenntnis von Strukturen und Ähnlichem", "date": "ÄÄÄÄ-01"}}
	label := e.Short()
	if !utf8.ValidString(label) || !strings.HasPrefix(label, "Über die Möglichkeit") || !strings.HasSuffix(label, "…, n.d.") {
		t.Fatalf("label %q", label)
	}
	// 45 two-byte letters: a byte cut at 37 lands inside a letter.
	long := Entry{Key: "k", Type: "misc", Fields: map[string]string{"title": strings.Repeat("ä", 45)}}.Short()
	if !utf8.ValidString(long) || long != strings.Repeat("ä", 37)+"…, n.d." {
		t.Fatalf("label %q", long)
	}
	if got := (Entry{Key: "k", Type: "misc", Fields: map[string]string{"title": "T", "date": "2021-05-01"}}).Short(); got != "T, 2021" {
		t.Fatal(got)
	}
}
