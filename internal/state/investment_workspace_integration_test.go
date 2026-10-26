package state

import (
	"errors"
	"paro/internal/market"
	"testing"
	"time"
)

func TestIntegrationInvestmentMarketIsolationPersistenceAndDelivery(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	c := DefaultMarketConfig()
	first, err := app.SaveMarketConfig(ctx, p1, "market-config", c)
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.SaveMarketConfig(ctx, p1, "market-config", c)
	if err != nil || again.ID != first.ID {
		t.Fatal("duplicate config", err)
	}
	if _, err = app.MarketConfig(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign config", err)
	}
	if _, err = app.SaveMarketConfig(ctx, p2, "foreign", c); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign write", err)
	}
	if _, err = app.SaveMarketConfig(other, p2, "market-config", c); err != nil {
		t.Fatal("scoped key", err)
	}
	series := market.Series{Instrument: c.Watchlist[0], Currency: "USD", Exchange: "NASDAQ", Provider: "twelvedata", Interval: "1day", RetrievedAt: time.Now().UTC(), Candles: []market.Candle{{Date: "2026-10-08", Open: 10, High: 12, Low: 9, Close: 11}}}
	snapshot, err := app.SaveMarketSnapshot(ctx, p1, "snapshot", market.Snapshot{ConfigID: first.ID, Series: series})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Analysis.Score != nil {
		t.Fatal("invented score")
	}
	read, err := app.MarketSnapshot(ctx, p1, first.ID, series.Instrument.Key())
	if err != nil || read.ID != snapshot.ID {
		t.Fatal("saved snapshot", err)
	}
	read, err = app.MarketSnapshotDelivery(ctx, p1, "snapshot", first.ID, series.Instrument.Key())
	if err != nil || read.ID != snapshot.ID {
		t.Fatal("delivery", err)
	}
	if _, err = app.MarketSnapshotDelivery(ctx, p1, "snapshot", first.ID, "MSFT:NASDAQ"); !errors.Is(err, ErrConflict) {
		t.Fatal("different input reused key", err)
	}
	if _, err = app.MarketSnapshot(other, p1, first.ID, series.Instrument.Key()); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign snapshot", err)
	}
	news := market.News{RetrievedAt: time.Now().UTC(), Items: []market.NewsItem{{ID: "source", Title: "Official communication", URL: market.Feeds()[0].URL}}, Feeds: []market.FeedState{{Name: "Fed"}, {Name: "Fed speeches"}, {Name: "ECB"}}}
	n, err := app.SaveMarketNews(ctx, p1, "news", news)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.MarketNews(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign news", err)
	}
	delivery, err := app.MarketNewsDelivery(ctx, p1, "news")
	if err != nil || delivery.ID != n.ID {
		t.Fatal("news delivery", err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	saved, err := fresh.MarketConfig(ctx, p1)
	if err != nil || saved.ID != first.ID {
		t.Fatal("config recovery", err)
	}
	recovered, err := fresh.MarketNews(ctx, p1)
	if err != nil || recovered.ID != n.ID {
		t.Fatal("news recovery", err)
	}
	var count int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'", first.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate audit", count, err)
	}
}
