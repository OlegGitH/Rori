package state

import (
	"encoding/json"
	"errors"
	"paro/internal/domain"
	"paro/internal/market"
	"strings"
	"testing"
	"time"
)

func TestIntegrationInvestmentNewsImpactSixSourceContextBudget(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	n := market.News{RetrievedAt: time.Now().UTC(), Feeds: []market.FeedState{{}, {}, {}}}
	for i := 0; i < 6; i++ {
		n.Items = append(n.Items, market.NewsItem{ID: ID(), Title: strings.Repeat("economic policy ", 18), URL: "https://www.ecb.europa.eu/press/" + ID() + ".html"})
	}
	news, err := app.SaveMarketNews(ctx, project, "batch-news", n)
	if err != nil {
		t.Fatal(err)
	}
	in := market.ImpactRequest{Method: market.ImpactMethod, NewsRecordID: news.ID, Watchlist: DefaultMarketConfig().Watchlist}
	in.Scope = market.ImpactScope(in.Watchlist, "")
	for _, item := range n.Items {
		source := market.HeadlineSource(item)
		source.Coverage = "article_excerpt"
		source.Excerpt = strings.Repeat("x", 1800)
		saved, e := app.SaveImpactSource(ctx, project, item.ID, source)
		if e != nil {
			t.Fatal(e)
		}
		in.Sources = append(in.Sources, saved)
	}
	id, err := app.CreateImpactWork(ctx, project, "batch-impact", in)
	if err != nil {
		t.Fatal("six captured excerpts exceed work budget", err)
	}
	raw, err := app.WorkItem(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var work struct {
		Prompt string    `json:"prompt"`
		Brief  WorkBrief `json:"brief"`
	}
	if json.Unmarshal(raw, &work) != nil || len(work.Prompt) > 32768 || len(work.Brief.InputIDs) != 6 {
		t.Fatal("invalid context packaging")
	}
}

func TestIntegrationInvestmentNewsImpactPersistenceIsolationAndReview(t *testing.T) {
	admin, app, ctx, other, p1, _ := alienIntegration(t)
	n := market.News{RetrievedAt: time.Now().UTC(), Items: []market.NewsItem{{ID: "economic", Title: "Official monetary policy communication", URL: "https://www.ecb.europa.eu/press/test.html"}}, Feeds: []market.FeedState{{}, {}, {}}}
	news, err := app.SaveMarketNews(ctx, p1, "impact-news", n)
	if err != nil {
		t.Fatal(err)
	}
	source := market.HeadlineSource(n.Items[0])
	saved, err := app.SaveImpactSource(ctx, p1, "impact-source", source)
	if err != nil {
		t.Fatal(err)
	}
	source.Excerpt = "Changed public content"
	source.RetrievedAt = source.RetrievedAt.Add(time.Hour)
	again, err := app.SaveImpactSource(ctx, p1, "impact-source", source)
	if err != nil || again.RecordID != saved.RecordID || again.Excerpt != saved.Excerpt {
		t.Fatal("capture redelivery", err)
	}
	in := market.ImpactRequest{Method: market.ImpactMethod, NewsRecordID: news.ID, Watchlist: DefaultMarketConfig().Watchlist, Sources: []market.ArticleSource{saved}}
	in.Scope = market.ImpactScope(in.Watchlist, "")
	workID, err := app.CreateImpactWork(ctx, p1, "impact-work", in)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := app.CreateImpactWork(ctx, p1, "impact-work", in)
	if err != nil || retry != workID {
		t.Fatal("duplicate work", err)
	}
	if _, err = app.MarketImpacts(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign impact", err)
	}
	if _, err = app.ImpactExistingRun(other, p1, workID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign cached run", err)
	}
	if _, err = app.CreateImpactWork(other, p1, "foreign", in); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign source accepted", err)
	}
	delivery, frozen, err := app.ImpactWorkDelivery(ctx, p1, "impact-work")
	if err != nil || delivery != workID || frozen.Sources[0].RecordID != saved.RecordID || frozen.Sources[0].Excerpt != "" {
		t.Fatal("frozen refs", err)
	}
	run, err := app.Submit(ctx, Submit{WorkID: workID, Key: "impact-run"}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Message) > 32768 {
		t.Fatal("context budget exceeded")
	}
	report := market.ImpactReport{Method: market.ImpactMethod, Items: []market.NewsImpact{{NewsID: "economic", Summary: "Potential funding-cost transmission", Factors: market.ImpactFactors{Breadth: 3, Severity: 2, Likelihood: 2, Surprise: 0}, Confidence: 70, Horizon: "weeks", Affected: []market.Exposure{{Kind: "rates", Target: "Euro area borrowing costs", Direction: "uncertain", Mechanism: "Funding costs depend on policy and expectations."}}, Rationale: "Possible transmission is an inference, not a measured price response.", Counterargument: "Actual expectations and price observations are missing.", Citations: []string{"economic"}}}}
	raw, _ := json.Marshal(report)
	if err = app.Finish(ctx, run.ID, "completed", string(raw), ""); err != nil {
		t.Fatal(err)
	}
	out, err := app.MarketImpacts(ctx, p1)
	if err != nil || out[0].Status != "review_required" || len(out[0].Items) != 0 {
		t.Fatal("unreviewed score leaked", out, err)
	}
	// Test-only database fixture of an accepted independent review. Production
	// writes these records through the existing specialist/critic activities.
	research, critic := ID(), ID()
	for _, j := range []struct{ id, role, parent string }{{research, "research", ""}, {critic, "critic", research}} {
		_, err = admin.Pool.Exec(ctx, `INSERT INTO jobs(id,run_id,step,assigned_role,status,objective,context,success_criteria,parent_job_id,organization_id) VALUES($1,$2,$1,$3,'completed','test assessment','fixture','[]',$4,$5)`, j.id, run.ID, j.role, nullable(j.parent), OrganizationID(ctx))
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = admin.Pool.Exec(ctx, `INSERT INTO results(id,job_id,report,organization_id) VALUES($1,$2,$3,$4)`, ID(), critic, jsonBytes(domain.Report{Summary: "Test accepted review", Verdict: "accept", Findings: []string{}, Evidence: []string{}, Uncertainties: []string{}, FollowUps: []string{}}), OrganizationID(ctx))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	out, err = fresh.MarketImpacts(ctx, p1)
	if err != nil || out[0].Status != "completed" || len(out[0].Items) != 1 || out[0].Items[0].Score != 44 || out[0].Items[0].Confidence != 40 {
		t.Fatal("recovered reviewed assessment", out, err)
	}
	_, err = admin.Pool.Exec(ctx, `UPDATE runs SET answer='{"method":"bad"}' WHERE id=$1`, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	out, err = fresh.MarketImpacts(ctx, p1)
	if err != nil || out[0].Status != "invalid_report" || len(out[0].Items) != 0 {
		t.Fatal("invalid score leaked", out, err)
	}
	var count int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'", workID).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate event", count, err)
	}
}
