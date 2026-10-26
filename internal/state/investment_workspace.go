package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"paro/internal/market"
	"strings"
	"time"
)

const marketConfigSource = "investment-market-config/v1"
const marketSnapshotSource = "investment-market-snapshot/v1"
const marketNewsSource = "investment-market-news/v1"

type MarketConfig struct {
	ID           string              `json:"id"`
	Ref          string              `json:"ref"`
	Provider     string              `json:"provider"`
	CredentialID string              `json:"credential_id"`
	StrategyID   string              `json:"strategy_id"`
	Model        string              `json:"model"`
	Watchlist    []market.Instrument `json:"watchlist"`
	CreatedAt    time.Time           `json:"created_at"`
}

func DefaultMarketConfig() MarketConfig {
	return MarketConfig{Provider: "twelvedata", StrategyID: "sma-trend", Watchlist: []market.Instrument{
		{Symbol: "AAPL", Exchange: "NASDAQ", Name: "Apple", Region: "US", Kind: "stock"},
		{Symbol: "MSFT", Exchange: "NASDAQ", Name: "Microsoft", Region: "US", Kind: "stock"},
		{Symbol: "SAP", Exchange: "XETRA", Name: "SAP", Region: "Europe", Kind: "stock"},
	}}
}
func (c MarketConfig) Validate() error {
	if c.Provider != "twelvedata" || len(c.CredentialID) > 128 || len(c.Model) > 128 || len(c.Watchlist) < 1 || len(c.Watchlist) > 12 {
		return ErrInvalid
	}
	if _, ok := market.StrategyByID(c.StrategyID); !ok {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, i := range c.Watchlist {
		if i.Validate() != nil || seen[i.Key()] {
			return ErrInvalid
		}
		seen[i.Key()] = true
	}
	return nil
}

// Records are immutable typed work inputs, which already provide forced RLS,
// transactional audit and organization-scoped idempotency. No request changes
// the database schema or overwrites a source snapshot.
func (s *Store) saveMarketInput(ctx context.Context, project, source, title, key string, content any) (string, string, error) {
	raw, err := s.CreateWork(ctx, WorkInput{Kind: "input", Title: title, ProjectID: project, Key: key, Brief: WorkBrief{Source: source, Content: string(jsonBytes(content)), Priority: "normal", Sensitivity: "confidential"}})
	if err != nil {
		return "", "", err
	}
	var v struct {
		ID  string `json:"id"`
		Ref string `json:"ref"`
	}
	err = json.Unmarshal(raw, &v)
	return v.ID, v.Ref, err
}
func (s *Store) marketInput(ctx context.Context, project, source, config, instrument string) (string, string, time.Time, []byte, error) {
	var id, ref, raw string
	var created time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&found); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT id,ref,created_at,brief->>'content' FROM work_items WHERE project_id=$1 AND kind='input' AND brief->>'source'=$2 AND ($3='' OR (brief->>'content')::jsonb->>'config_id'=$3) AND ($4='' OR (brief->>'content')::jsonb->'series'->'instrument'->>'symbol'||':'||((brief->>'content')::jsonb->'series'->'instrument'->>'exchange')=$4) ORDER BY created_at DESC,id DESC LIMIT 1`, project, source, config, instrument).Scan(&id, &ref, &created, &raw)
	})
	return id, ref, created, []byte(raw), err
}
func (s *Store) MarketConfig(ctx context.Context, project string) (MarketConfig, error) {
	id, ref, created, raw, err := s.marketInput(ctx, project, marketConfigSource, "", "")
	if errors.Is(err, ErrNotFound) {
		// Missing config is allowed only for a project in this organization.
		if _, e := s.Project(ctx, project); e != nil {
			return MarketConfig{}, e
		}
		return DefaultMarketConfig(), nil
	}
	var c MarketConfig
	if err != nil {
		return c, err
	}
	if json.Unmarshal(raw, &c) != nil || c.Validate() != nil {
		return c, ErrInvalid
	}
	c.ID = id
	c.Ref = ref
	c.CreatedAt = created
	return c, nil
}
func (s *Store) SaveMarketConfig(ctx context.Context, project, key string, c MarketConfig) (MarketConfig, error) {
	if c.ID != "" || c.Ref != "" || !c.CreatedAt.IsZero() || c.Validate() != nil {
		return c, ErrInvalid
	}
	if c.CredentialID != "" {
		provider, _, _, _, err := s.CredentialIdentity(ctx, c.CredentialID)
		if err != nil {
			return c, err
		}
		if provider != c.Provider {
			return c, ErrInvalid
		}
	}
	id, _, err := s.saveMarketInput(ctx, project, marketConfigSource, "Investment market configuration", key, c)
	if err != nil {
		return c, err
	}
	_, ref, created, raw, err := s.marketInputByID(ctx, project, marketConfigSource, id)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(raw, &c) != nil {
		return c, ErrInvalid
	}
	c.ID = id
	c.Ref = ref
	c.CreatedAt = created
	return c, nil
}
func (s *Store) marketInputByID(ctx context.Context, project, source, id string) (string, string, time.Time, []byte, error) {
	var ref, raw string
	var created time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT ref,created_at,brief->>'content' FROM work_items WHERE id=$1 AND project_id=$2 AND brief->>'source'=$3 AND kind='input'`, id, project, source).Scan(&ref, &created, &raw)
	})
	return id, ref, created, []byte(raw), err
}
func (s *Store) MarketSnapshot(ctx context.Context, project, config, instrument string) (*market.Snapshot, error) {
	id, ref, _, raw, err := s.marketInput(ctx, project, marketSnapshotSource, config, instrument)
	if errors.Is(err, ErrNotFound) {
		if _, e := s.Project(ctx, project); e != nil {
			return nil, e
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v market.Snapshot
	if json.Unmarshal(raw, &v) != nil || market.ValidateSeries(v.Series) != nil {
		return nil, ErrInvalid
	}
	v.ID = id
	v.Ref = ref
	return &v, nil
}
func (s *Store) SaveMarketSnapshot(ctx context.Context, project, key string, v market.Snapshot) (*market.Snapshot, error) {
	if v.ID != "" || v.Ref != "" || v.ConfigID == "" || market.ValidateSeries(v.Series) != nil {
		return nil, ErrInvalid
	}
	_, _, _, raw, err := s.marketInputByID(ctx, project, marketConfigSource, v.ConfigID)
	if err != nil {
		return nil, err
	}
	var config MarketConfig
	if json.Unmarshal(raw, &config) != nil {
		return nil, ErrInvalid
	}
	found := false
	for _, i := range config.Watchlist {
		if i == v.Series.Instrument {
			found = true
		}
	}
	if !found {
		return nil, ErrInvalid
	}
	v.Analysis = market.Analyze(v.Series.Candles)
	id, ref, err := s.saveMarketInput(ctx, project, marketSnapshotSource, "Daily market observations · "+v.Series.Instrument.Key(), key, v)
	if err != nil {
		return nil, err
	}
	v.ID = id
	v.Ref = ref
	return &v, nil
}
func (s *Store) MarketNews(ctx context.Context, project string) (*market.News, error) {
	id, ref, _, raw, err := s.marketInput(ctx, project, marketNewsSource, "", "")
	if errors.Is(err, ErrNotFound) {
		if _, e := s.Project(ctx, project); e != nil {
			return nil, e
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var n market.News
	if json.Unmarshal(raw, &n) != nil {
		return nil, ErrInvalid
	}
	n.ID = id
	n.Ref = ref
	return &n, nil
}
func (s *Store) SaveMarketNews(ctx context.Context, project, key string, n market.News) (*market.News, error) {
	if n.ID != "" || n.Ref != "" || n.RetrievedAt.IsZero() || len(n.Items) > 18 || len(n.Feeds) != len(market.Feeds()) || len(jsonBytes(n)) > 14000 {
		return nil, ErrInvalid
	}
	for _, i := range n.Items {
		if strings.TrimSpace(i.Title) == "" || !validArticleURL(i.URL) {
			return nil, ErrInvalid
		}
	}
	id, ref, err := s.saveMarketInput(ctx, project, marketNewsSource, "Economic news and official commentary", key, n)
	if err != nil {
		return nil, err
	}
	n.ID = id
	n.Ref = ref
	return &n, nil
}

func (s *Store) marketDelivery(ctx context.Context, project, source, key string) (string, string, []byte, error) {
	var id, ref, raw, foundProject, foundSource string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var exists string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&exists); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT id,ref,project_id,brief->>'source',brief->>'content' FROM work_items WHERE operation_key=$1`, actorUserID(ctx)+":"+key).Scan(&id, &ref, &foundProject, &foundSource, &raw)
	})
	if err == nil && (foundProject != project || foundSource != source) {
		return "", "", nil, ErrConflict
	}
	return id, ref, []byte(raw), err
}
func (s *Store) MarketSnapshotDelivery(ctx context.Context, project, key, config, instrument string) (*market.Snapshot, error) {
	id, ref, raw, err := s.marketDelivery(ctx, project, marketSnapshotSource, key)
	if errors.Is(err, ErrNotFound) {
		if _, e := s.Project(ctx, project); e != nil {
			return nil, e
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v market.Snapshot
	if json.Unmarshal(raw, &v) != nil || market.ValidateSeries(v.Series) != nil {
		return nil, ErrInvalid
	}
	if v.ConfigID != config || v.Series.Instrument.Key() != instrument {
		return nil, ErrConflict
	}
	v.ID = id
	v.Ref = ref
	return &v, nil
}
func (s *Store) MarketNewsDelivery(ctx context.Context, project, key string) (*market.News, error) {
	id, ref, raw, err := s.marketDelivery(ctx, project, marketNewsSource, key)
	if errors.Is(err, ErrNotFound) {
		if _, e := s.Project(ctx, project); e != nil {
			return nil, e
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v market.News
	if json.Unmarshal(raw, &v) != nil {
		return nil, ErrInvalid
	}
	v.ID = id
	v.Ref = ref
	return &v, nil
}
