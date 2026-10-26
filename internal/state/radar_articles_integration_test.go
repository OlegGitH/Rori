package state

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"sync"
	"testing"
)

func TestIntegrationRadarArticlePersistenceIsolationAndHistory(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	in := testRadarArticle()
	in.ProjectID = p1
	a, e := app.SaveRadarArticle(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	if a.Version != 1 || a.Ref == "" || a.EditorialStatus != "review_pending" {
		t.Fatal(a)
	}
	var wg sync.WaitGroup
	fail := make(chan error, 4)
	for j := 0; j < 4; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := app.SaveRadarArticle(ctx, in)
			if e != nil {
				fail <- e
			} else if v.VersionID != a.VersionID {
				fail <- ErrConflict
			}
		}()
	}
	wg.Wait()
	close(fail)
	for e := range fail {
		t.Fatal(e)
	}
	in.Content.Title = "Changed payload"
	if _, e = app.SaveRadarArticle(ctx, in); !errors.Is(e, ErrConflict) {
		t.Fatal("key mismatch", e)
	}
	in = testRadarArticle()
	in.ProjectID = p2
	in.OperationKey = "foreign-project"
	if _, e = app.SaveRadarArticle(ctx, in); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign parent", e)
	}
	if _, e = app.RadarArticle(other, a.Slug); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign lookup", e)
	}
	if rows, e := app.RadarArticles(other, "", "", 50); e != nil || len(rows) != 0 {
		t.Fatal("list leaked", e)
	}
	in = testRadarArticle()
	in.ProjectID = p2
	in.OperationKey = "own-overlap"
	if _, e = app.SaveRadarArticle(other, in); e != nil {
		t.Fatal("scoped slug", e)
	}
	in = testRadarArticle()
	in.ProjectID = p1
	in.BaseVersion = 1
	in.OperationKey = "version-2"
	in.Content.Title = "Revised explainer"
	b, e := app.SaveRadarArticle(ctx, in)
	if e != nil || b.Version != 2 || b.ID != a.ID {
		t.Fatal("revision", e, b)
	}
	in.OperationKey = "stale"
	if _, e = app.SaveRadarArticle(ctx, in); !errors.Is(e, ErrConflict) {
		t.Fatal("lost update", e)
	}
	var count int
	if e = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM radar_article_versions WHERE article_id=$1", a.ID).Scan(&count); e != nil || count != 2 {
		t.Fatal("duplicate history", count, e)
	}
	if e = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='radar.article.saved'", a.ID).Scan(&count); e != nil || count != 2 {
		t.Fatal("duplicate events", count, e)
	}
	err := app.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, "UPDATE radar_article_versions SET content='{}' WHERE article_id=$1", a.ID)
		return e
	})
	if err == nil {
		t.Fatal("mutable history")
	}
	for _, table := range []string{"radar_articles", "radar_article_versions"} {
		var rls, forced bool
		if e = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&rls, &forced); e != nil || !rls || !forced {
			t.Fatal("missing forced RLS", table, e)
		}
	}
	history, e := app.RadarArticleHistory(ctx, a.Slug)
	if e != nil || len(history) != 2 || history[1].VersionID != a.VersionID {
		t.Fatal("history lost", e, history)
	}
	if _, e = app.RadarArticleHistory(other, "nonexistent"); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign history", e)
	}
	// Reconstruct the application repository with the same credentials/pool.
	reopened := &Store{Pool: app.Pool}
	got, e := reopened.RadarArticle(ctx, a.Slug)
	if e != nil || got.VersionID != b.VersionID || got.Content.Title != "Revised explainer" {
		t.Fatal("not persistent", e, got)
	}
}
