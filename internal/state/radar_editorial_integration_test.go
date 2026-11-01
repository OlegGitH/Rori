package state

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"testing"
	"time"
)

func TestIntegrationRadarEditorialRevisionBindingAndPublication(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	in := testRadarArticle()
	in.ProjectID = project
	a, e := app.SaveRadarArticle(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	review := RadarEditorialInput{VersionID: a.VersionID, ContentHash: a.ContentHash, Action: "publish", Note: "Publish", Key: "publish-without-review"}
	if _, e = app.ReviewRadarArticle(ctx, a.Slug, review); !errors.Is(e, ErrConflict) {
		t.Fatal("unverified publication", e)
	}
	review.Action = "verify"
	review.Key = "review-v1"
	review.Checks = []RadarSourceCheck{{SourceID: "paper", Verdict: "supported", Note: "Inspected the cited experimental method; scope is limited to local measurement", CheckedAt: time.Now().UTC()}}
	first, e := app.ReviewRadarArticle(ctx, a.Slug, review)
	if e != nil {
		t.Fatal(e)
	}
	again, e := app.ReviewRadarArticle(ctx, a.Slug, review)
	if e != nil || again.ID != first.ID {
		t.Fatal("duplicate review", e)
	}
	review.Action = "publish"
	review.Key = "publish-v1"
	review.Checks = nil
	if _, e = app.ReviewRadarArticle(other, a.Slug, review); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross tenant publication", e)
	}
	if _, e = app.ReviewRadarArticle(ctx, a.Slug, review); e != nil {
		t.Fatal(e)
	}
	a, e = app.RadarArticle(ctx, a.Slug)
	if e != nil || a.EditorialStatus != "published" {
		t.Fatal("publication missing", a.EditorialStatus, e)
	}
	in.BaseVersion = 1
	in.OperationKey = "new-unreviewed-version"
	in.Content.Title = "Changed scientific claim"
	b, e := app.SaveRadarArticle(ctx, in)
	if e != nil || b.EditorialStatus != "review_pending" {
		t.Fatal("review carried onto modified content", e)
	}
	if _, e = app.ReviewRadarArticle(ctx, b.Slug, review); e == nil {
		t.Fatal("old revision published new content")
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE radar_editorial_reviews SET note='rewritten' WHERE id=$1`, first.ID)
		return e
	}); e == nil {
		t.Fatal("mutable review")
	}
	history, e := app.RadarArticleHistory(ctx, a.Slug)
	if e != nil || len(history) != 2 || history[1].EditorialStatus != "published" {
		t.Fatal("published revision history lost", e)
	}
	review.VersionID = b.VersionID
	review.ContentHash = b.ContentHash
	review.Action = "verify"
	review.Key = "contradiction"
	review.Checks = []RadarSourceCheck{{SourceID: "paper", Verdict: "contradicted", Note: "Contradicted", CheckedAt: time.Now().UTC()}}
	if _, e = app.ReviewRadarArticle(ctx, b.Slug, review); !errors.Is(e, ErrConflict) {
		t.Fatal("contradicted source verified", e)
	}
}

func TestIntegrationRadarEditorialOrderingSurvivesOlderTransactionTimestamp(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	article := testRadarArticle()
	article.ProjectID = project
	a, e := app.SaveRadarArticle(ctx, article)
	if e != nil {
		t.Fatal(e)
	}
	review := RadarEditorialInput{VersionID: a.VersionID, ContentHash: a.ContentHash, Action: "verify", Note: "Synthetic test editorial check", Key: "verify", Checks: []RadarSourceCheck{{SourceID: "paper", Verdict: "limited", Note: "Test fixture only", CheckedAt: time.Now().UTC()}}}
	if _, e = app.ReviewRadarArticle(ctx, a.Slug, review); e != nil {
		t.Fatal(e)
	}
	review.Action = "publish"
	review.Key = "publish"
	review.Checks = nil
	if _, e = app.ReviewRadarArticle(ctx, a.Slug, review); e != nil {
		t.Fatal(e)
	}
	// Reproduce a later action whose transaction began earlier than publication.
	// The insertion ordinal, not transaction start time, must determine authority.
	e = app.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `INSERT INTO radar_editorial_reviews(id,article_id,version_id,action,content_hash,source_checks,note,actor,operation_key,request_hash,created_at) VALUES($1,$2,$3,'withdraw',$4,'[]','Withdraw after waiting for the writer lock','user:owner','withdraw','test-hash',now()-interval '1 hour')`, ID(), a.ID, a.VersionID, a.ContentHash)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	a, e = app.RadarArticle(ctx, a.Slug)
	if e != nil || a.EditorialStatus != "withdrawn" {
		t.Fatal("withdrawal lost behind older transaction timestamp", a.EditorialStatus, e)
	}
}
