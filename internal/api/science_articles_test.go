package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"paro/internal/science/manuscript"
	"paro/internal/state"
)

func TestScienceManuscriptAuthorizationAndLimits(t *testing.T) {
	base := "/v1/projects/p/science"
	id := "/0b9a3a9e-5f4e-4c11-9d5e-6c1a1f0b2c3d"
	reads := []string{"/articles", "/articles" + id, "/articles" + id + "/revisions", "/articles" + id + "/export", "/articles" + id + "/builds", "/files", "/files" + id + "/content", "/bibliography", "/bibliography/export"}
	writes := map[string]string{"/articles": http.MethodPost, "/articles" + id: http.MethodPut, "/articles" + id + "/revisions": http.MethodPost, "/articles" + id + "/builds": http.MethodPost, "/manuscripts/render": http.MethodPost, "/files": http.MethodPost, "/bibliography/import": http.MethodPost, "/bibliography" + id: http.MethodPut}
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		for _, path := range reads {
			if !authorized(p, httptest.NewRequest(http.MethodGet, base+path, nil)) {
				t.Fatal(role, "cannot read", path)
			}
		}
		for path, method := range writes {
			if got := authorized(p, httptest.NewRequest(method, base+path, nil)); got != (role != "viewer") {
				t.Fatal(role, method, path, got)
			}
		}
	}
	limit := func(method, path string) []appliedLimit {
		r := httptest.NewRequest(method, base+path, nil)
		return requestPolicies(r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{OrganizationID: "o", User: state.User{ID: "u"}})))
	}
	if l := limit(http.MethodPost, "/manuscripts/render"); len(l) != 1 || l[0].policy.Name != "science-render" || l[0].policy.Limit < 120 {
		t.Fatal("preview limit", l)
	}
	if l := limit(http.MethodPost, "/articles"+id+"/builds"); len(l) != 2 || l[0].policy.Limit != 10 {
		t.Fatal("build limit", l)
	}
	if l := limit(http.MethodPost, "/bibliography"+id+"/verify"); len(l) != 1 || l[0].policy.Name != "science-doi" {
		t.Fatal("doi limit", l)
	}
	if l := limit(http.MethodPut, "/articles"+id); l[0].policy.Name != "mutation-user" {
		t.Fatal("autosave should use the normal mutation limit", l)
	}
}

func sampleSource() state.ScienceArticleSource {
	body := "# Intro\n\nAs shown [@smith2020].\n\n![Plot.](figures/plot.png){#fig:p}\n"
	entry := manuscript.Entry{Key: "smith2020", Type: "article", Fields: map[string]string{"title": "Agents", "author": "Smith, J.", "year": "2020"}}
	a := state.ScienceArticle{ID: "a1", Ref: "ART-0001", Title: `A "quoted" title`, Format: "markdown", Status: "draft", Abstract: "Short.", Authors: []manuscript.Author{{Name: "Ada", ORCID: "0000-0002-1825-0097"}}, Keywords: []string{"agents"}, Body: body, Engine: "pdflatex"}
	doc := manuscript.ParseMarkdown(body, manuscript.Known{})
	return state.ScienceArticleSource{Article: a, Revision: 2, ContentSHA256: strings.Repeat("a", 64), Document: doc, Entries: []manuscript.Entry{entry},
		Files: []state.ScienceSourceFile{{Path: "figures/plot.png", Version: 3, SHA256: manuscript.SHA256([]byte("png")), Data: []byte("png")}}, At: time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)}
}

func TestScienceExportBundles(t *testing.T) {
	src := sampleSource()
	md, err := exportBundle(src, "markdown", []byte("%PDF"), &state.ScienceArticleBuild{ID: "b", Builder: "latexmk", Engine: "pdflatex"})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string][]byte{}
	for _, f := range md {
		byPath[f.Path] = f.Data
	}
	for _, want := range []string{"article.md", "references.bib", "figures/plot.png", "article.pdf", "README.md", "manifest.json", "SHA256SUMS"} {
		if byPath[want] == nil {
			t.Fatal("missing", want)
		}
	}
	if !strings.HasPrefix(string(byPath["article.md"]), "---\ntitle: \"A \\\"quoted\\\" title\"\nauthor:\n  - name: \"Ada\"\n    orcid: \"0000-0002-1825-0097\"\n") {
		t.Fatal("front matter", string(byPath["article.md"][:120]))
	}
	for _, line := range strings.Split(strings.TrimSpace(string(byPath["SHA256SUMS"])), "\n") {
		sum, path, _ := strings.Cut(line, "  ")
		if manuscript.SHA256(byPath[path]) != sum {
			t.Fatal("SHA256SUMS mismatch for", path)
		}
	}
	if !strings.Contains(string(byPath["manifest.json"]), `"project_file_version": 3`) {
		t.Fatal("manifest lacks file versions", string(byPath["manifest.json"]))
	}
	tex, err := exportBundle(src, "latex", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tex[len(tex)-1].Data), "main.tex") {
		t.Fatal("latex bundle has no main.tex")
	}
	one, _ := manuscript.Zip(tex, src.At)
	two, _ := manuscript.Zip(tex, src.At)
	if !bytes.Equal(one, two) {
		t.Fatal("revision export is not reproducible")
	}
	z, err := zip.NewReader(bytes.NewReader(one), int64(len(one)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if f.Name == "main.tex" {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			if !strings.Contains(string(b), `\citep{smith2020}`) || !strings.Contains(string(b), `\includegraphics[width=0.8\linewidth]{figures/plot.png}`) {
				t.Fatal("converted LaTeX", string(b))
			}
		}
	}
	src.Article.Format = "latex"
	if _, err := exportBundle(src, "markdown", nil, nil); err == nil {
		t.Fatal("LaTeX article exported as Markdown")
	}
	src.Files[0].Path = "manifest.json"
	if _, err := exportBundle(src, "latex", nil, nil); err == nil {
		t.Fatal("project file overwrote the manifest")
	}
	src.Files[0].Path = "Manifest.JSON"
	if _, err := exportBundle(src, "latex", nil, nil); err == nil {
		t.Fatal("a case variant overwrote the manifest on a case-insensitive disk")
	}
}

func TestScienceBuildRefusesProjectFilesThatReplaceGeneratedOnes(t *testing.T) {
	for _, path := range []string{"main.tex", "references.bib", "References.bib"} {
		src := sampleSource()
		src.Files[0].Path = path
		if _, err := buildFiles(src); !errors.Is(err, state.ErrInvalid) {
			t.Fatalf("%s replaced a generated build file: %v", path, err)
		}
	}
}

func TestScienceBuildSourceHash(t *testing.T) {
	files, err := buildFiles(sampleSource())
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Path != "main.tex" || files[1].Path != "references.bib" || files[2].Path != "figures/plot.png" {
		t.Fatal("build layout", files)
	}
	a := sourceHash(files, "latexmk", "pdflatex")
	reversed := []manuscript.File{files[2], files[1], files[0]}
	if a != sourceHash(reversed, "latexmk", "pdflatex") || a == sourceHash(files, "latexmk", "xelatex") || a == sourceHash(files, "tectonic", "pdflatex") {
		t.Fatal("source hash must ignore order and include builder and engine")
	}
}

func TestScienceFileHeadersNeverServeActiveContent(t *testing.T) {
	for media, want := range map[string]string{"image/png": "inline", "application/pdf": "inline", "text/html": "attachment", "image/svg+xml": "inline", "application/javascript": "attachment"} {
		h := http.Header{}
		fileHeaders(h, media, "figures/x.bin", "abc", true)
		if !strings.HasPrefix(h.Get("Content-Disposition"), want) {
			t.Fatal(media, h.Get("Content-Disposition"))
		}
		if want == "attachment" && h.Get("Content-Type") != "application/octet-stream" {
			t.Fatal("active type served as itself", media)
		}
		if media != "application/pdf" && !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
			t.Fatal("missing sandbox for", media)
		}
	}
}

func TestCrossrefEntryMapping(t *testing.T) {
	var work crossrefWork
	work.Type, work.Title, work.ContainerTitle = "journal-article", []string{"Deep <i>learning</i> & agents"}, []string{"Nature"}
	work.Author = append(work.Author, struct {
		Given  string `json:"given"`
		Family string `json:"family"`
		Name   string `json:"name"`
	}{Given: "Yann", Family: "LeCun"})
	work.Issued.DateParts = [][]int{{2015, 5}}
	work.Page, work.Volume = "436-444", "521"
	e := entryFromCrossref(work, "10.1038/nature14539")
	if e.Key != "lecun2015deep" || e.Type != "article" || e.Fields["title"] != `Deep learning \& agents` || e.Fields["pages"] != "436--444" || e.Fields["journal"] != "Nature" || e.Fields["author"] != "LeCun, Yann" {
		t.Fatalf("%+v", e)
	}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	if k := suggestKey(crossrefWork{}, "", "10.1/x-y"); !manuscript.ValidKey(k) || !strings.HasPrefix(k, "doi10") {
		t.Fatal("fallback key", k)
	}
}

func TestCrossrefKeepsURLVerbatimAndIgnoresMissingYear(t *testing.T) {
	var work crossrefWork
	if err := json.Unmarshal([]byte(`{"type":"book-chapter","title":["Chapter"],"URL":"http://dx.doi.org/10.1007/978-3-319-24277-4_9","issued":{"date-parts":[[null]]}}`), &work); err != nil {
		t.Fatal(err)
	}
	e := entryFromCrossref(work, "10.1007/978-3-319-24277-4_9")
	if e.Fields["url"] != "http://dx.doi.org/10.1007/978-3-319-24277-4_9" {
		t.Fatalf("url escaped as text: %q", e.Fields["url"])
	}
	if _, ok := e.Fields["year"]; ok || issuedYear(work) != "" {
		t.Fatalf("undated work got year %q", e.Fields["year"])
	}
	work.URL = "http://example.org/{x}"
	if _, ok := entryFromCrossref(work, "10.1/x").Fields["url"]; ok {
		t.Fatal("a url with braces would break the entry")
	}
}

func TestArticleLimitFitsEscapedLaTeXAndSaysWhenTooLarge(t *testing.T) {
	// 1 MiB of backslashes is valid article text; JSON doubles it on the wire.
	body, _ := json.Marshal(map[string]string{"body": strings.Repeat(`\`, 1<<20), "abstract": strings.Repeat("a", 10000)})
	var in struct{ Body, Abstract string }
	r := httptest.NewRequest("PUT", "/", bytes.NewReader(body))
	if err := decodeWithin(httptest.NewRecorder(), r, &in, articleRequestLimit); err != nil || len(in.Body) != 1<<20 {
		t.Fatal("escaped article text refused:", err)
	}
	r = httptest.NewRequest("PUT", "/", bytes.NewReader(body))
	err := decodeWithin(httptest.NewRecorder(), r, &in, 1<<20)
	if !errors.Is(err, state.ErrInvalid) || !strings.Contains(err.Error(), "larger than 1048576 bytes") {
		t.Fatalf("oversize body error %v", err)
	}
}

func TestBuildGateSharesTheBuilderAcrossTenants(t *testing.T) {
	g := &buildGate{total: 2, busy: map[string]bool{}}
	leaveA, _ := g.enter("org_a")
	if leaveA == nil {
		t.Fatal("first build refused")
	}
	if leave, why := g.enter("org_a"); leave != nil || !strings.Contains(why, "your organization") {
		t.Fatal("one tenant took a second slot:", why)
	}
	leaveB, _ := g.enter("org_b")
	if leaveB == nil {
		t.Fatal("another tenant was locked out by the first")
	}
	if leave, why := g.enter("org_c"); leave != nil || !strings.Contains(why, "busy") {
		t.Fatal("more builds than slots:", why)
	}
	leaveA()
	if leave, _ := g.enter("org_c"); leave == nil {
		t.Fatal("a freed slot was not reused")
	}
}
