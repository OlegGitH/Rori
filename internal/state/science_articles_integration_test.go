package state

import (
	"errors"
	"strings"
	"testing"
	"time"

	"paro/internal/science/manuscript"
)

func TestIntegrationScienceArticlesRevisionsFilesAndBuilds(t *testing.T) {
	admin, app, ctx, other, p1, _ := alienIntegration(t)

	// Bibliography: same key and content is idempotent; a different entry under the key is refused.
	entry := ScienceBibInput{CiteKey: "smith2020", EntryType: "article", Fields: map[string]string{"title": "Agents", "author": "Smith, John", "year": "2020", "doi": "https://doi.org/10.1000/abc"}}
	bib, err := app.SaveScienceBibEntry(ctx, p1, "", entry)
	if err != nil || bib.Fields["doi"] != "10.1000/abc" || bib.Short != "Smith, 2020" {
		t.Fatal("bib", bib, err)
	}
	if again, err := app.SaveScienceBibEntry(ctx, p1, "", entry); err != nil || again.ID != bib.ID {
		t.Fatal("bib replay", err)
	}
	entry.Fields = map[string]string{"title": "Other"}
	if _, err := app.SaveScienceBibEntry(ctx, p1, "", entry); !errors.Is(err, ErrConflict) {
		t.Fatal("duplicate key accepted", err)
	}
	parsed, problems := manuscript.ParseBibTeX("@book{lee2019, title={Book}, author={Lee, Kim}, year=2019}\n@misc{smith2020, title={Dup}}")
	imported, err := app.ImportScienceBibliography(ctx, p1, parsed, problems)
	if err != nil || len(imported.Created) != 1 || len(imported.Existing) != 1 || imported.Existing[0] != "smith2020" {
		t.Fatal("import", imported, err)
	}

	// Files: same bytes are not a new version; new bytes are; the key replays.
	f1, v1, err := app.UploadScienceFile(ctx, p1, ScienceUpload{Path: "figures/plot.png", MediaType: "image/png", Data: []byte("first"), Key: "up-1"})
	if err != nil || v1.Number != 1 || f1.SHA256 != manuscript.SHA256([]byte("first")) {
		t.Fatal("upload", err)
	}
	if _, same, err := app.UploadScienceFile(ctx, p1, ScienceUpload{Path: "figures/plot.png", MediaType: "image/png", Data: []byte("first"), Key: "up-1b"}); err != nil || same.Number != 1 {
		t.Fatal("identical upload made a version", same, err)
	}
	if _, replay, err := app.UploadScienceFile(ctx, p1, ScienceUpload{Path: "figures/plot.png", Data: []byte("first"), Key: "up-1"}); err != nil || replay.ID != v1.ID {
		t.Fatal("upload replay", err)
	}
	if _, _, err := app.UploadScienceFile(ctx, p1, ScienceUpload{Path: "../etc/passwd", Data: []byte("x"), Key: "bad"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("escaping path accepted", err)
	}

	// Articles: creation replays, drafts conflict on stale versions.
	a, err := app.CreateScienceArticle(ctx, p1, "Who authorized this?", "markdown", "create-1")
	if err != nil || a.Version != 1 || !strings.HasPrefix(a.Ref, "ART-") || !strings.Contains(a.Body, "# Introduction") {
		t.Fatal("create", a, err)
	}
	if again, err := app.CreateScienceArticle(ctx, p1, "Who authorized this?", "markdown", "create-1"); err != nil || again.ID != a.ID {
		t.Fatal("create replay", err)
	}
	draft := ScienceArticleInput{Version: 1, Title: "Who authorized this?", Body: "# Intro\n\nKnown [@smith2020].\n\n![Plot.](figures/plot.png){#fig:p}\n", Authors: []manuscript.Author{{Name: "Ada", ORCID: "0000-0002-1825-0097"}}, Key: "save-1"}
	saved, err := app.SaveScienceArticle(ctx, p1, a.ID, draft)
	if err != nil || saved.Version != 2 {
		t.Fatal("save", err)
	}
	if replay, err := app.SaveScienceArticle(ctx, p1, a.ID, draft); err != nil || replay.Version != 2 {
		t.Fatal("save replay", err)
	}
	stale := draft
	stale.Key, stale.Body = "save-2", "changed"
	if _, err := app.SaveScienceArticle(ctx, p1, a.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatal("stale save accepted", err)
	}
	bad := draft
	bad.Version, bad.Key, bad.Authors = 2, "save-3", []manuscript.Author{{Name: "Ada", ORCID: "0000-0002-1825-0098"}}
	if _, err := app.SaveScienceArticle(ctx, p1, a.ID, bad); !errors.Is(err, ErrInvalid) {
		t.Fatal("bad ORCID accepted", err)
	}
	if _, err := app.ChangeScienceArticle(ctx, p1, a.ID, "st-0", "status", "review", saved.Version); !errors.Is(err, ErrConflict) {
		t.Fatal("review without a revision", err)
	}

	// Revision 1 pins the bibliography entry and file version 1.
	r1, err := app.CreateScienceArticleRevision(ctx, p1, a.ID, saved.Version, "First complete draft", "rev-1")
	if err != nil || r1.Number != 1 || len(r1.Files) != 1 || r1.Files[0].Version != 1 || len(r1.Bibliography) != 1 || hasErrors(r1.Diagnostics) {
		t.Fatalf("revision %+v %v", r1, err)
	}
	if again, err := app.CreateScienceArticleRevision(ctx, p1, a.ID, saved.Version, "First complete draft", "rev-1"); err != nil || again.ID != r1.ID {
		t.Fatal("revision replay", err)
	}
	if _, err := app.CreateScienceArticleRevision(ctx, p1, a.ID, saved.Version, "No change", "rev-1b"); !errors.Is(err, ErrConflict) {
		t.Fatal("empty revision accepted", err)
	}
	ready, err := app.ChangeScienceArticle(ctx, p1, a.ID, "st-1", "status", "ready", saved.Version)
	if err != nil || ready.Status != "ready" {
		t.Fatal("ready", err)
	}
	if _, err := app.ChangeScienceArticle(ctx, p1, a.ID, "st-2", "status", "published", ready.Version); !errors.Is(err, ErrConflict) {
		t.Fatal("published without a research output", err)
	}

	// A new file version changes the draft's content but not revision 1.
	if _, v2, err := app.UploadScienceFile(ctx, p1, ScienceUpload{Path: "figures/plot.png", MediaType: "image/png", Data: []byte("second"), Key: "up-2"}); err != nil || v2.Number != 2 {
		t.Fatal("second version", err)
	}
	if _, err := app.ChangeScienceArticle(ctx, p1, a.ID, "st-3", "status", "submitted", ready.Version); !errors.Is(err, ErrConflict) {
		t.Fatal("submitted with a changed file", err)
	}
	pinned, err := app.ScienceArticleSource(ctx, p1, a.ID, 1)
	if err != nil || len(pinned.Files) != 1 || string(pinned.Files[0].Data) != "first" || pinned.ContentSHA256 != r1.ContentSHA256 || len(pinned.Entries) != 1 {
		t.Fatal("revision source is not pinned", err)
	}
	current, err := app.ScienceArticleSource(ctx, p1, a.ID, 0)
	if err != nil || string(current.Files[0].Data) != "second" || current.ContentSHA256 == r1.ContentSHA256 {
		t.Fatal("draft source", err)
	}

	// Builds: only the three newest draft previews keep their PDFs; revision builds keep theirs.
	for i := range 4 {
		if _, err := app.RecordScienceArticleBuild(ctx, p1, a.ID, ScienceBuildInput{Status: "succeeded", Builder: "latexmk", Engine: "pdflatex", SourceSHA256: strings.Repeat("b", 64), PDF: []byte{'%', byte('0' + i)}, Duration: time.Second}); err != nil {
			t.Fatal("draft build", err)
		}
	}
	rev, err := app.RecordScienceArticleBuild(ctx, p1, a.ID, ScienceBuildInput{Revision: 1, Status: "succeeded", Builder: "latexmk", Engine: "pdflatex", SourceSHA256: strings.Repeat("c", 64), PDF: []byte("%rev"), Log: "ok\x00"})
	if err != nil {
		t.Fatal("revision build", err)
	}
	failed, err := app.RecordScienceArticleBuild(ctx, p1, a.ID, ScienceBuildInput{Status: "failed", Builder: "tectonic", Engine: "xelatex", SourceSHA256: strings.Repeat("d", 64), Log: "! Undefined control sequence."})
	if err != nil || failed.HasPDF || failed.PDFSHA256 != nil {
		t.Fatal("failed build", err)
	}
	builds, err := app.ScienceArticleBuilds(ctx, p1, a.ID)
	if err != nil || len(builds) != 6 {
		t.Fatal("builds", len(builds), err)
	}
	kept := 0
	for _, b := range builds {
		if b.Revision == nil && b.HasPDF {
			kept++
		}
	}
	if kept != scienceDraftPreviews {
		t.Fatal("draft previews kept", kept)
	}
	if found, err := app.ScienceRevisionBuild(ctx, p1, a.ID, 1, strings.Repeat("c", 64), "latexmk", "pdflatex"); err != nil || found == nil || found.ID != rev.ID {
		t.Fatal("revision build reuse", found, err)
	}
	if _, pdf, err := app.ScienceArticleBuildPDF(ctx, p1, a.ID, rev.ID); err != nil || string(pdf) != "%rev" {
		t.Fatal("revision pdf", err)
	}

	// Export finds a revision's PDF directly, beyond the 20 builds the list shows.
	for range 21 {
		if _, err := app.RecordScienceArticleBuild(ctx, p1, a.ID, ScienceBuildInput{Status: "failed", Builder: "latexmk", Engine: "pdflatex", SourceSHA256: strings.Repeat("e", 64), Log: "x"}); err != nil {
			t.Fatal("later build", err)
		}
	}
	if found, pdf, err := app.ScienceRevisionPDF(ctx, p1, a.ID, 1); err != nil || found == nil || found.ID != rev.ID || string(pdf) != "%rev" {
		t.Fatal("revision pdf after newer builds", found, err)
	}
	if found, pdf, err := app.ScienceRevisionPDF(ctx, p1, a.ID, 2); err != nil || found != nil || pdf != nil {
		t.Fatal("revision without a build", found, err)
	}
	if found, _, err := app.ScienceRevisionPDF(other, p1, a.ID, 1); err != nil || found != nil {
		t.Fatal("foreign revision pdf", found, err)
	}

	// Entry lookup and references.bib do not depend on the capped library list.
	if got, err := app.ScienceBibEntry(ctx, p1, bib.ID); err != nil || got.CiteKey != "smith2020" {
		t.Fatal("bib entry by id", got, err)
	}
	if _, err := app.ScienceBibEntry(other, p1, bib.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign bib entry", err)
	}
	if all, err := app.ScienceBibliographyAll(ctx, p1); err != nil || len(all) != 2 || all[0].CiteKey != "lee2019" || all[1].CiteKey != "smith2020" {
		t.Fatal("whole bibliography", all, err)
	}

	// History is append-only even for the application role.
	for _, stmt := range []string{
		"UPDATE science_article_revisions SET message='rewritten' WHERE article_id='" + a.ID + "'",
		"UPDATE science_file_versions SET note='rewritten' WHERE file_id='" + f1.ID + "'",
		"UPDATE science_article_builds SET pdf=NULL WHERE id='" + rev.ID + "'",
		"UPDATE science_article_builds SET log='x' WHERE id='" + failed.ID + "'",
		"DELETE FROM science_article_builds WHERE id='" + failed.ID + "'",
		"UPDATE science_articles SET format='latex' WHERE id='" + a.ID + "'",
		"UPDATE science_files SET path='other.png' WHERE id='" + f1.ID + "'",
	} {
		if _, err := admin.Pool.Exec(ctx, stmt); err == nil {
			t.Fatal("history rewritten:", stmt)
		}
	}

	// Another organization sees nothing.
	if _, err := app.ScienceArticle(other, p1, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign article read", err)
	}
	if _, _, _, err := app.ScienceFileContent(other, p1, f1.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign file read", err)
	}
	if _, err := app.ScienceBibliography(other, p1, false); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign bibliography read", err)
	}
	for _, table := range []string{"science_articles", "science_article_revisions", "science_files", "science_file_versions", "science_bibliography", "science_article_builds"} {
		var enabled, forced bool
		if err := admin.Pool.QueryRow(ctx, "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&enabled, &forced); err != nil || !enabled || !forced {
			t.Fatal("RLS", table, err)
		}
	}
}
