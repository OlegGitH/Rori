package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"paro/internal/egress"
	"paro/internal/science/manuscript"
	"paro/internal/state"
)

const scienceGenerator = "Rori Scientist Lab 0.3.0"

// articleRequestLimit bounds a request that carries article text. The text
// itself is capped at 1 MiB after decoding (validArticle); JSON escapes every
// backslash, quote and newline, so LaTeX can nearly double on the wire, and
// the metadata (50 authors, a 10,000-character abstract) adds up to ~100 KB.
const articleRequestLimit = 2<<20 + 256<<10

func scienceBuilder() (manuscript.Builder, bool) {
	return manuscript.FindBuilder(os.Getenv, exec.LookPath)
}

type articleView struct {
	Article  state.ScienceArticle `json:"article"`
	Document *manuscript.Document `json:"document"`
}

func (s *Server) articleView(ctx context.Context, project string, a state.ScienceArticle) (articleView, error) {
	known, err := s.Store.ScienceKnown(ctx, project)
	if err != nil {
		return articleView{}, err
	}
	return articleView{Article: a, Document: state.AnalyzeScienceArticle(a.Format, a.Body, known)}, nil
}

func (s *Server) scienceArticles(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceArticles(r.Context(), r.PathValue("id"), r.URL.Query().Get("archived") == "true")
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}

func (s *Server) createScienceArticle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title  string `json:"title"`
		Format string `json:"format"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	a, err := s.Store.CreateScienceArticle(r.Context(), r.PathValue("id"), in.Title, in.Format, r.Header.Get("Idempotency-Key"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view, err := s.articleView(r.Context(), r.PathValue("id"), a)
	s.respond(w, r, view, err, 201)
}

func (s *Server) scienceArticle(w http.ResponseWriter, r *http.Request) {
	a, err := s.Store.ScienceArticle(r.Context(), r.PathValue("id"), r.PathValue("article"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view, err := s.articleView(r.Context(), r.PathValue("id"), a)
	s.respond(w, r, view, err, 200)
}

func (s *Server) saveScienceArticle(w http.ResponseWriter, r *http.Request) {
	var in state.ScienceArticleInput
	if err := decodeWithin(w, r, &in, articleRequestLimit); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	a, err := s.Store.SaveScienceArticle(r.Context(), r.PathValue("id"), r.PathValue("article"), in)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view, err := s.articleView(r.Context(), r.PathValue("id"), a)
	s.respond(w, r, view, err, 200)
}

func (s *Server) changeScienceArticle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int    `json:"version"`
		Action  string `json:"action"`
		Status  string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	a, err := s.Store.ChangeScienceArticle(r.Context(), r.PathValue("id"), r.PathValue("article"), r.Header.Get("Idempotency-Key"), in.Action, in.Status, in.Version)
	s.respond(w, r, a, err, 200)
}

func (s *Server) scienceArticleRevisions(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceArticleRevisions(r.Context(), r.PathValue("id"), r.PathValue("article"))
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}

func (s *Server) createScienceArticleRevision(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int    `json:"version"`
		Message string `json:"message"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.CreateScienceArticleRevision(r.Context(), r.PathValue("id"), r.PathValue("article"), in.Version, in.Message, r.Header.Get("Idempotency-Key"))
	s.respond(w, r, out, err, 201)
}

func (s *Server) scienceArticleRevision(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		s.respond(w, r, nil, state.ErrNotFound, 0)
		return
	}
	out, err := s.Store.ScienceArticleRevision(r.Context(), r.PathValue("id"), r.PathValue("article"), n)
	s.respond(w, r, out, err, 200)
}

func (s *Server) renderScienceManuscript(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Format string `json:"format"`
		Body   string `json:"body"`
	}
	if err := decodeWithin(w, r, &in, articleRequestLimit); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if (in.Format != "markdown" && in.Format != "latex") || len(in.Body) > 1<<20 {
		s.respond(w, r, nil, fmt.Errorf("%w: choose markdown or latex and at most 1 MiB of text", state.ErrInvalid), 0)
		return
	}
	known, err := s.Store.ScienceKnown(r.Context(), r.PathValue("id"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, state.AnalyzeScienceArticle(in.Format, in.Body, known), nil, 200)
}

// ---- export and build ----

func revisionParam(r *http.Request) (int, error) {
	v := r.URL.Query().Get("revision")
	if v == "" || v == "draft" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%w: revision must be a positive number or draft", state.ErrInvalid)
	}
	return n, nil
}

func articleMeta(a state.ScienceArticle) manuscript.Meta {
	return manuscript.Meta{Title: a.Title, Authors: a.Authors, Abstract: a.Abstract, Keywords: a.Keywords}
}

func bibliographyText(entries []manuscript.Entry) []byte {
	var b strings.Builder
	for i, e := range entries {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(e.BibTeX())
	}
	return []byte(b.String())
}

// mainTeX is the LaTeX the builder compiles and the LaTeX export contains.
func mainTeX(src state.ScienceArticleSource) []byte {
	if src.Article.Format == "latex" {
		return []byte(src.Article.Body)
	}
	return []byte(manuscript.MarkdownToLaTeX(src.Document, articleMeta(src.Article)))
}

// collision reports the generated file a project file would replace. The
// comparison ignores case: macOS and Windows folders, where builds run and
// exports are unpacked, treat Main.tex and main.tex as one file.
func collision(path string, generated ...string) (string, bool) {
	for _, g := range generated {
		if strings.EqualFold(path, g) {
			return g, true
		}
	}
	return "", false
}

func buildFiles(src state.ScienceArticleSource) ([]manuscript.File, error) {
	// references.bib is always present, so unknown keys build as "?" instead
	// of failing on a missing database.
	files := []manuscript.File{{Path: "main.tex", Data: mainTeX(src)}, {Path: "references.bib", Data: bibliographyText(src.Entries)}}
	for _, f := range src.Files {
		if g, ok := collision(f.Path, "main.tex", "references.bib"); ok {
			return nil, fmt.Errorf("%w: project file %s would replace the generated %s in the build; rename it", state.ErrInvalid, f.Path, g)
		}
		files = append(files, manuscript.File{Path: f.Path, Data: f.Data})
	}
	return files, nil
}

func sourceHash(files []manuscript.File, builder, engine string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "builder %s\nengine %s\n", builder, engine)
	sorted := append([]manuscript.File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	for _, f := range sorted {
		fmt.Fprintf(&b, "%s  %s\n", manuscript.SHA256(f.Data), f.Path)
	}
	return manuscript.SHA256([]byte(b.String()))
}

func frontMatter(a state.ScienceArticle) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var b strings.Builder
	b.WriteString("---\ntitle: " + q(a.Title) + "\n")
	if len(a.Authors) > 0 {
		b.WriteString("author:\n")
		for _, au := range a.Authors {
			b.WriteString("  - name: " + q(au.Name) + "\n")
			if au.Affiliation != "" {
				b.WriteString("    affiliation: " + q(au.Affiliation) + "\n")
			}
			if au.ORCID != "" {
				b.WriteString("    orcid: " + q(au.ORCID) + "\n")
			}
		}
	}
	if strings.TrimSpace(a.Abstract) != "" {
		b.WriteString("abstract: " + q(a.Abstract) + "\n")
	}
	if len(a.Keywords) > 0 {
		keys, _ := json.Marshal(a.Keywords)
		b.WriteString("keywords: " + string(keys) + "\n")
	}
	b.WriteString("bibliography: references.bib\nlink-citations: true\n---\n\n")
	return b.String()
}

type manifestFile struct {
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
	SHA256  string `json:"sha256"`
	Version int    `json:"project_file_version,omitempty"`
}

// exportBundle lays out a self-contained article folder: the source, its
// bibliography, every project file it uses, a PDF when one was built for this
// revision, a manifest and SHA256SUMS for `shasum -a 256 -c SHA256SUMS`.
func exportBundle(src state.ScienceArticleSource, format string, pdf []byte, build *state.ScienceArticleBuild) ([]manuscript.File, error) {
	a := src.Article
	files := []manuscript.File{}
	readme := ""
	switch format {
	case "markdown":
		if a.Format != "markdown" {
			return nil, fmt.Errorf("%w: a LaTeX article exports as LaTeX", state.ErrInvalid)
		}
		files = append(files, manuscript.File{Path: "article.md", Data: []byte(frontMatter(a) + a.Body)})
		readme = "Build a PDF with pandoc:\n\n    pandoc article.md --citeproc -o article.pdf\n\nor open main.tex from the LaTeX export.\n"
	case "latex":
		files = append(files, manuscript.File{Path: "main.tex", Data: mainTeX(src)})
		readme = "Build the PDF with latexmk (TeX Live or MacTeX):\n\n    latexmk -pdf main.tex\n\nThe folder also opens as an Overleaf project.\n"
	default:
		return nil, fmt.Errorf("%w: export as markdown or latex", state.ErrInvalid)
	}
	files = append(files, manuscript.File{Path: "references.bib", Data: bibliographyText(src.Entries)})
	versions := map[string]int{}
	for _, f := range src.Files {
		if _, ok := collision(f.Path, "article.md", "main.tex", "references.bib", "article.pdf", "manifest.json", "SHA256SUMS", "README.md"); ok {
			return nil, fmt.Errorf("%w: project file %s collides with a generated export file; rename it", state.ErrInvalid, f.Path)
		}
		files = append(files, manuscript.File{Path: f.Path, Data: f.Data})
		versions[f.Path] = f.Version
	}
	if pdf != nil {
		files = append(files, manuscript.File{Path: "article.pdf", Data: pdf})
	}
	revision := "draft (not a permanent revision)"
	if src.Revision > 0 {
		revision = fmt.Sprintf("revision %d", src.Revision)
	}
	files = append(files, manuscript.File{Path: "README.md", Data: []byte(fmt.Sprintf("# %s\n\n%s · %s · exported by %s\n\n%s\nVerify every file against the manifest:\n\n    shasum -a 256 -c SHA256SUMS\n", a.Title, a.Ref, revision, scienceGenerator, readme))})
	listed := []manifestFile{}
	for _, f := range files {
		listed = append(listed, manifestFile{Path: f.Path, Bytes: len(f.Data), SHA256: manuscript.SHA256(f.Data), Version: versions[f.Path]})
	}
	manifest := map[string]any{
		"generator": scienceGenerator, "article": map[string]any{"id": a.ID, "ref": a.Ref, "title": a.Title, "format": a.Format, "status": a.Status},
		"revision": src.Revision, "content_sha256": src.ContentSHA256, "source_time": src.At.UTC(), "export_format": format, "files": listed,
	}
	if build != nil {
		manifest["pdf_build"] = map[string]any{"id": build.ID, "builder": build.Builder, "engine": build.Engine, "source_sha256": build.SourceSHA256, "pdf_sha256": build.PDFSHA256}
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	files = append(files, manuscript.File{Path: "manifest.json", Data: append(raw, '\n')})
	var sums strings.Builder
	for _, f := range files {
		fmt.Fprintf(&sums, "%s  %s\n", manuscript.SHA256(f.Data), f.Path)
	}
	return append(files, manuscript.File{Path: "SHA256SUMS", Data: []byte(sums.String())}), nil
}

func (s *Server) exportScienceArticle(w http.ResponseWriter, r *http.Request) {
	revision, err := revisionParam(r)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	project, id := r.PathValue("id"), r.PathValue("article")
	src, err := s.Store.ScienceArticleSource(r.Context(), project, id, revision)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var pdf []byte
	var build *state.ScienceArticleBuild
	if revision > 0 {
		if build, pdf, err = s.Store.ScienceRevisionPDF(r.Context(), project, id, revision); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = src.Article.Format
	}
	files, err := exportBundle(src, format, pdf, build)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := manuscript.Zip(files, src.At)
	if err != nil {
		s.respond(w, r, nil, fmt.Errorf("%w: %s", state.ErrInvalid, err), 0)
		return
	}
	name := src.Article.Ref + "-draft"
	if revision > 0 {
		name = fmt.Sprintf("%s-r%d", src.Article.Ref, revision)
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.zip"`, name, format))
	w.Header().Set("X-Content-SHA256", manuscript.SHA256(data))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

// buildGate bounds PDF builds: a few at once on the host, and one per tenant,
// so one tenant building in a loop cannot hold every slot while others wait.
type buildGate struct {
	mu    sync.Mutex
	total int
	busy  map[string]bool
}

// enter takes a slot for the organization, or says why it cannot.
func (g *buildGate) enter(organization string) (leave func(), refused string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case g.busy[organization]:
		return nil, "Another PDF from your organization is building. Try again in a few seconds."
	case len(g.busy) >= g.total:
		return nil, "The PDF builder is busy. Try again in a few seconds."
	}
	g.busy[organization] = true
	return func() {
		g.mu.Lock()
		delete(g.busy, organization)
		g.mu.Unlock()
	}, ""
}

// A LaTeX run takes a core and a few hundred MB, so latexmk builds use half
// the cores, 1-4, each in its own folder. Every tectonic run shares one
// package cache that it fills on demand, so tectonic builds go one at a time.
var (
	scienceBuilds  = &buildGate{total: max(1, min(4, runtime.NumCPU()/2)), busy: map[string]bool{}}
	tectonicBuilds = &buildGate{total: 1, busy: map[string]bool{}}
)

func (s *Server) buildScienceArticle(w http.ResponseWriter, r *http.Request) {
	builder, ok := scienceBuilder()
	if !ok {
		write(w, 503, map[string]string{"error": "No LaTeX builder on the Rori host. Install TeX Live, MacTeX or tectonic (or set RORI_SCIENCE_LATEX), or export the LaTeX bundle and build it elsewhere."})
		return
	}
	var in struct {
		Revision int `json:"revision"`
	}
	if err := decode(w, r, &in); err != nil || in.Revision < 0 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	project, id := r.PathValue("id"), r.PathValue("article")
	src, err := s.Store.ScienceArticleSource(r.Context(), project, id, in.Revision)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	files, err := buildFiles(src)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	engine := src.Article.Engine
	if builder.Kind == "tectonic" {
		engine = "xelatex"
	}
	hash := sourceHash(files, builder.Kind, engine)
	if in.Revision > 0 {
		if done, err := s.Store.ScienceRevisionBuild(r.Context(), project, id, in.Revision, hash, builder.Kind, engine); err != nil || done != nil {
			s.respond(w, r, done, err, 200)
			return
		}
	}
	gate := scienceBuilds
	if builder.Kind == "tectonic" {
		gate = tectonicBuilds
	}
	leave, refused := gate.enter(state.OrganizationID(r.Context()))
	if leave == nil {
		w.Header().Set("Retry-After", "10")
		write(w, 429, map[string]string{"error": refused})
		return
	}
	defer leave()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(110 * time.Second))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 90*time.Second)
	defer cancel()
	result, buildErr := builder.Build(ctx, files, engine, src.At)
	record := state.ScienceBuildInput{Revision: in.Revision, Status: "succeeded", Builder: builder.Kind, Engine: engine, SourceSHA256: hash, PDF: result.PDF, Log: result.Log, Duration: result.Duration}
	if buildErr != nil {
		record.Status, record.PDF = "failed", nil
		if !errors.Is(buildErr, manuscript.ErrBuildFailed) {
			if s.Log != nil {
				s.Log.Error("science.build", "article", id, "error", buildErr)
			}
			record.Log = "The build could not start: " + buildErr.Error() + "\n" + record.Log
		} else {
			record.Log = buildErr.Error() + "\n" + record.Log
		}
	}
	out, err := s.Store.RecordScienceArticleBuild(context.WithoutCancel(r.Context()), project, id, record)
	s.respond(w, r, out, err, 201)
}

func (s *Server) scienceArticleBuilds(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceArticleBuilds(r.Context(), r.PathValue("id"), r.PathValue("article"))
	b, ok := scienceBuilder()
	s.respond(w, r, map[string]any{"items": out, "builder": map[string]any{"available": ok, "kind": b.Kind, "offline": b.Offline}}, err, 200)
}

func (s *Server) scienceArticleBuildPDF(w http.ResponseWriter, r *http.Request) {
	build, pdf, err := s.Store.ScienceArticleBuildPDF(r.Context(), r.PathValue("id"), r.PathValue("article"), r.PathValue("build"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	name := "draft"
	if build.Revision != nil {
		name = "r" + strconv.Itoa(*build.Revision)
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="article-%s.pdf"`, name))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(200)
	_, _ = w.Write(pdf)
}

// ---- files ----

func (s *Server) scienceFiles(w http.ResponseWriter, r *http.Request) {
	items, usage, err := s.Store.ScienceFiles(r.Context(), r.PathValue("id"), r.URL.Query().Get("archived") == "true")
	s.respond(w, r, map[string]any{"items": items, "usage": usage}, err, 200)
}

func (s *Server) uploadScienceFile(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(2 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(2 * time.Minute))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, state.ScienceFileMaxBytes+1))
	if err != nil {
		write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "files are limited to 25 MiB"})
		return
	}
	q := r.URL.Query()
	file, version, err := s.Store.UploadScienceFile(r.Context(), r.PathValue("id"), state.ScienceUpload{Path: q.Get("path"), MediaType: r.Header.Get("Content-Type"), Note: q.Get("note"), Description: q.Get("description"), Data: data, Key: r.Header.Get("Idempotency-Key")})
	s.respond(w, r, map[string]any{"file": file, "version": version}, err, 201)
}

func (s *Server) scienceFileVersions(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceFileVersions(r.Context(), r.PathValue("id"), r.PathValue("file"))
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}

var inlineMedia = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/svg+xml": true, "application/pdf": true, "text/plain": true}

// scienceFileContent serves stored bytes so they can never run as part of the
// lab: active types download as attachments and every response is sandboxed.
func (s *Server) scienceFileContent(w http.ResponseWriter, r *http.Request) {
	version := 0
	if v := r.URL.Query().Get("version"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			s.respond(w, r, nil, state.ErrNotFound, 0)
			return
		}
		version = n
	}
	file, v, data, err := s.Store.ScienceFileContent(r.Context(), r.PathValue("id"), r.PathValue("file"), version)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	fileHeaders(w.Header(), v.MediaType, file.Path, v.SHA256, version > 0)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func fileHeaders(h http.Header, media, path, sum string, pinned bool) {
	disposition := "attachment"
	if inlineMedia[media] {
		disposition = "inline"
	} else {
		media = "application/octet-stream"
	}
	h.Set("Content-Type", media)
	h.Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, path[strings.LastIndexByte(path, '/')+1:]))
	if media != "application/pdf" {
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	}
	h.Set("X-Content-SHA256", sum)
	if pinned {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
}

func (s *Server) changeScienceFile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.ChangeScienceFile(r.Context(), r.PathValue("id"), r.PathValue("file"), in.Action)
	s.respond(w, r, out, err, 200)
}

// ---- bibliography ----

func (s *Server) scienceBibliography(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceBibliography(r.Context(), r.PathValue("id"), r.URL.Query().Get("archived") == "true")
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}

func (s *Server) saveScienceBibEntry(w http.ResponseWriter, r *http.Request) {
	var in state.ScienceBibInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	status := 201
	if r.PathValue("entry") != "" {
		status = 200
	}
	out, err := s.Store.SaveScienceBibEntry(r.Context(), r.PathValue("id"), r.PathValue("entry"), in)
	s.respond(w, r, out, err, status)
}

func (s *Server) changeScienceBibEntry(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action  string `json:"action"`
		Version int    `json:"version"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.ChangeScienceBibEntry(r.Context(), r.PathValue("id"), r.PathValue("entry"), in.Action, in.Version)
	s.respond(w, r, out, err, 200)
}

func (s *Server) importScienceBibliography(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BibTeX string `json:"bibtex"`
	}
	if err := decodeWithin(w, r, &in, 2*articleRequestLimit); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if len(in.BibTeX) > 2<<20 {
		s.respond(w, r, nil, fmt.Errorf("%w: import at most 2 MiB of BibTeX at a time", state.ErrInvalid), 0)
		return
	}
	entries, problems := manuscript.ParseBibTeX(in.BibTeX)
	out, err := s.Store.ImportScienceBibliography(r.Context(), r.PathValue("id"), entries, problems)
	s.respond(w, r, out, err, 200)
}

func (s *Server) exportScienceBibliography(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ScienceBibliographyAll(r.Context(), r.PathValue("id"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var b strings.Builder
	for i, e := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(e.BibTeX)
	}
	w.Header().Set("Content-Type", "application/x-bibtex; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="references.bib"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, b.String())
}

// crossrefWork is the part of a Crossref works record the lab uses.
type crossrefWork struct {
	DOI            string   `json:"DOI"`
	Type           string   `json:"type"`
	Title          []string `json:"title"`
	ContainerTitle []string `json:"container-title"`
	Publisher      string   `json:"publisher"`
	Volume         string   `json:"volume"`
	Issue          string   `json:"issue"`
	Page           string   `json:"page"`
	URL            string   `json:"URL"`
	Author         []struct {
		Given  string `json:"given"`
		Family string `json:"family"`
		Name   string `json:"name"`
	} `json:"author"`
	Issued struct {
		DateParts [][]int `json:"date-parts"`
	} `json:"issued"`
}

var errDOINotFound = errors.New("DOI not found")

// crossref looks a DOI up through the organization's egress rules. It sends
// no user identity; only the DOI leaves the system.
func (s *Server) crossref(ctx context.Context, doi string) (crossrefWork, error) {
	var work crossrefWork
	base := s.CrossrefURL
	if base == "" {
		base = "https://api.crossref.org"
	}
	client := &http.Client{Timeout: 10 * time.Second}
	if s.HTTPClient != nil {
		client.Transport = s.HTTPClient.Transport
	}
	client = egress.Client(client, s.Store, s.EgressOptions)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/works/"+url.PathEscape(doi), nil)
	if err != nil {
		return work, err
	}
	req.Header.Set("User-Agent", "Rori-Scientist-Lab/0.3")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return work, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return work, errDOINotFound
	}
	if resp.StatusCode != http.StatusOK {
		return work, fmt.Errorf("crossref returned %d", resp.StatusCode)
	}
	var envelope struct {
		Message crossrefWork `json:"message"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&envelope); err != nil {
		return work, err
	}
	return envelope.Message, nil
}

func (s *Server) doiFailure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, egress.ErrBlocked) || errors.Is(err, state.ErrConflict):
		write(w, 409, map[string]string{"error": "The organization's network rules block api.crossref.org. An administrator can allow it under Settings → Network."})
	case errors.Is(err, errDOINotFound):
		write(w, 404, map[string]string{"error": "Crossref has no record of this DOI. Check it, or the DOI may be registered with another agency such as DataCite."})
	default:
		if s.Log != nil {
			s.Log.Warn("science.crossref", "error", err)
		}
		write(w, 503, map[string]string{"error": "Crossref did not answer. Try again later."})
	}
}

var (
	markupRe  = regexp.MustCompile(`<[^>]{1,200}>`)
	keyUnsafe = regexp.MustCompile(`[^A-Za-z0-9]+`)
)
var bibSpecial = strings.NewReplacer(`&`, `\&`, `%`, `\%`, `#`, `\#`, `_`, `\_`, `$`, `\$`)

func crossrefText(s string) string {
	return bibSpecial.Replace(strings.Join(strings.Fields(markupRe.ReplaceAllString(s, "")), " "))
}

// entryFromCrossref proposes a bibliography entry. The author reviews it
// before it is saved.
func entryFromCrossref(work crossrefWork, doi string) manuscript.Entry {
	types := map[string]string{"journal-article": "article", "proceedings-article": "inproceedings", "book": "book", "monograph": "book", "edited-book": "book", "book-chapter": "incollection", "report": "techreport", "dissertation": "phdthesis", "dataset": "dataset", "posted-content": "misc"}
	kind := types[work.Type]
	if kind == "" {
		kind = "misc"
	}
	fields := map[string]string{"doi": doi}
	if len(work.Title) > 0 {
		fields["title"] = crossrefText(work.Title[0])
	}
	authors := []string{}
	for _, a := range work.Author {
		switch {
		case a.Family != "" && a.Given != "":
			authors = append(authors, crossrefText(a.Family)+", "+crossrefText(a.Given))
		case a.Family != "":
			authors = append(authors, crossrefText(a.Family))
		case a.Name != "":
			authors = append(authors, "{"+crossrefText(a.Name)+"}")
		}
	}
	if len(authors) > 0 {
		fields["author"] = strings.Join(authors, " and ")
	}
	if len(work.ContainerTitle) > 0 {
		switch kind {
		case "article":
			fields["journal"] = crossrefText(work.ContainerTitle[0])
		case "inproceedings", "incollection":
			fields["booktitle"] = crossrefText(work.ContainerTitle[0])
		}
	}
	if year := issuedYear(work); year != "" {
		fields["year"] = year
	}
	for k, v := range map[string]string{"volume": work.Volume, "number": work.Issue, "pages": strings.ReplaceAll(work.Page, "-", "--"), "publisher": work.Publisher} {
		if strings.TrimSpace(v) != "" {
			fields[k] = crossrefText(v)
		}
	}
	// BibTeX styles print url verbatim through \url, so escaping it as text
	// would put backslashes into the link.
	if u := strings.TrimSpace(work.URL); u != "" && !strings.ContainsAny(u, " {}\\") {
		fields["url"] = u
	}
	if fields["title"] == "" {
		fields["title"] = doi
	}
	return manuscript.Entry{Key: suggestKey(work, fields["year"], doi), Type: kind, Fields: fields}
}

// issuedYear is the publication year Crossref records, or "" when it has
// none: Crossref sends "date-parts":[[null]] for undated works, which decodes
// to 0 and must not read as the year 0.
func issuedYear(work crossrefWork) string {
	if len(work.Issued.DateParts) > 0 && len(work.Issued.DateParts[0]) > 0 && work.Issued.DateParts[0][0] > 0 {
		return strconv.Itoa(work.Issued.DateParts[0][0])
	}
	return ""
}

func asciiWord(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(manuscript.Plain(s)) {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func suggestKey(work crossrefWork, year, doi string) string {
	who := ""
	if len(work.Author) > 0 {
		who = asciiWord(work.Author[0].Family + work.Author[0].Name)
	}
	word := ""
	if len(work.Title) > 0 {
		for _, w := range strings.Fields(work.Title[0]) {
			if candidate := asciiWord(w); len(candidate) > 3 {
				word = candidate
				break
			}
		}
	}
	key := who + year + word
	if len(key) > 60 {
		key = key[:60]
	}
	if !manuscript.ValidKey(key) {
		key = "doi" + strings.Trim(keyUnsafe.ReplaceAllString(doi, "_"), "_")
		if len(key) > 60 {
			key = key[:60]
		}
	}
	return key
}

func (s *Server) lookupScienceDOI(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DOI string `json:"doi"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	doi, ok := manuscript.NormalizeDOI(in.DOI)
	if !ok {
		s.respond(w, r, nil, fmt.Errorf("%w: a DOI looks like 10.1234/abc", state.ErrInvalid), 0)
		return
	}
	work, err := s.crossref(r.Context(), doi)
	if err != nil {
		s.doiFailure(w, r, err)
		return
	}
	entry := entryFromCrossref(work, doi)
	s.respond(w, r, map[string]any{"entry": entry, "short": entry.Short(), "bibtex": entry.BibTeX(), "source": "Crossref"}, nil, 200)
}

func comparable(s string) string { return asciiWord(s) }

func (s *Server) verifyScienceDOI(w http.ResponseWriter, r *http.Request) {
	project, id := r.PathValue("id"), r.PathValue("entry")
	entry, err := s.Store.ScienceBibEntry(r.Context(), project, id)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	doi := entry.Fields["doi"]
	if doi == "" {
		s.respond(w, r, nil, fmt.Errorf("%w: add a DOI to the entry before checking it", state.ErrInvalid), 0)
		return
	}
	work, err := s.crossref(r.Context(), doi)
	status, record := "verified", map[string]any{"doi": doi, "registry": "Crossref"}
	switch {
	case errors.Is(err, errDOINotFound):
		status = "not_found"
	case err != nil:
		s.doiFailure(w, r, err)
		return
	default:
		title, year := "", ""
		if len(work.Title) > 0 {
			title = strings.Join(strings.Fields(markupRe.ReplaceAllString(work.Title[0], "")), " ")
		}
		year = issuedYear(work)
		record["title"], record["year"], record["type"] = title, year, work.Type
		if len(work.ContainerTitle) > 0 {
			record["container"] = work.ContainerTitle[0]
		}
		mine, theirs := comparable(entry.Fields["title"]), comparable(title)
		titleMatch := mine != "" && theirs != "" && (strings.Contains(mine, theirs) || strings.Contains(theirs, mine))
		yearMatch := entry.Fields["year"] == "" || year == "" || entry.Fields["year"] == year
		if !titleMatch || !yearMatch {
			status = "mismatch"
		}
	}
	out, err := s.Store.RecordScienceDOICheck(r.Context(), project, id, doi, status, record)
	s.respond(w, r, out, err, 200)
}
