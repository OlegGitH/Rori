package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type RadarFilter struct {
	Domain         string
	Status         string
	Classification string
	Horizon        string
	Query          string
	Limit          int
	Offset         int
}

func radarSince(period string, now time.Time) (time.Time, error) {
	switch period {
	case "", "7d":
		return now.AddDate(0, 0, -7), nil
	case "24h":
		return now.Add(-24 * time.Hour), nil
	case "30d":
		return now.AddDate(0, 0, -30), nil
	case "6m":
		return now.AddDate(0, -6, 0), nil
	case "1y":
		return now.AddDate(-1, 0, 0), nil
	default:
		return time.Time{}, fmt.Errorf("%w: unsupported radar period", ErrInvalid)
	}
}

func radarPage(filter *RadarFilter) error {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 100 || filter.Offset < 0 || len(filter.Query) > 512 || len(filter.Domain) > 128 || len(filter.Status) > 64 || len(filter.Classification) > 32 || len(filter.Horizon) > 32 {
		return ErrInvalid
	}
	return nil
}

func (s *Store) radarJSON(ctx context.Context, query string, args ...any) (json.RawMessage, error) {
	var data []byte
	err := s.tx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, query, args...).Scan(&data) })
	return json.RawMessage(data), normalize(err)
}

func (s *Store) RadarOverview(ctx context.Context, period string) (json.RawMessage, error) {
	since, err := radarSince(period, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return s.radarJSON(ctx, `
		SELECT jsonb_build_object(
		 'generated_at',now(),
		 'dataset','seeded_milestone_1',
		 'period',$1::text,
		 'last_analysis',(SELECT completed_at FROM radar_analysis_runs WHERE status='completed' ORDER BY completed_at DESC LIMIT 1),
		 'next_analysis',NULL,
		 'counts',jsonb_build_object(
		   'active_events',(SELECT count(*) FROM radar_events WHERE status IN ('active','developing')),
		   'active_forecasts',(SELECT count(*) FROM radar_forecasts WHERE status NOT IN ('invalidated','confirmed','resolved','expired')),
		   'new_signals',(SELECT count(*) FROM radar_signals WHERE last_updated >= $2::timestamptz),
		   'strengthened_forecasts',(SELECT count(DISTINCT forecast_id) FROM radar_forecast_updates WHERE created_at >= $2::timestamptz AND status IN ('strengthening','strongly_strengthening')),
		   'weakened_forecasts',(SELECT count(DISTINCT forecast_id) FROM radar_forecast_updates WHERE created_at >= $2::timestamptz AND status IN ('weakening','strongly_weakening')),
		   'invalidated_forecasts',(SELECT count(DISTINCT forecast_id) FROM radar_forecast_updates WHERE created_at >= $2::timestamptz AND status='invalidated')
		 ),
		 'domains',COALESCE((SELECT jsonb_agg(jsonb_build_object(
		   'slug',d.slug,'name',d.name,'direction',d.direction,'confidence',d.confidence,'impact',d.impact,'velocity',d.velocity,
		   'active_signals',(SELECT count(*) FROM radar_signals s WHERE s.domain=d.slug),
		   'active_forecasts',(SELECT count(*) FROM radar_forecasts f WHERE f.domain=d.slug AND f.status NOT IN ('invalidated','confirmed','resolved','expired')),
		   'most_important_change',d.most_important_change,'updated_at',d.updated_at
		 ) ORDER BY d.sort_order) FROM radar_domains d),'[]'::jsonb),
		 'developments',COALESCE((SELECT jsonb_agg(x.item ORDER BY x.importance_score DESC,x.start_date DESC) FROM (
		   SELECT e.importance_score,e.start_date,jsonb_build_object(
		    'id',e.id,'ref',e.ref,'slug',e.slug,'title',e.title,'summary',e.summary,'fact_summary',e.fact_summary,'analysis',e.analysis,
		    'domain',e.domain,'start_date',e.start_date,'status',e.status,'classification',e.classification,
		    'image_url',e.image_url,'image_alt',e.image_alt,'image_attribution',e.image_attribution,'image_source_url',e.image_source_url,'image_license',e.image_license,'image_kind',e.image_kind,
		    'importance_score',e.importance_score,'confidence',e.confidence,'source_count',(SELECT count(*) FROM radar_event_sources es WHERE es.event_id=e.id),
		    'forecast',(SELECT jsonb_build_object('id',f.id,'ref',f.ref,'title',f.title,'status',f.status,'confidence',f.confidence,
		      'previous_confidence',(SELECT u.previous_confidence FROM radar_forecast_updates u WHERE u.forecast_id=f.id ORDER BY u.created_at DESC LIMIT 1))
		      FROM radar_forecasts f JOIN radar_forecast_events fe ON fe.forecast_id=f.id WHERE fe.event_id=e.id ORDER BY f.impact DESC LIMIT 1)
		   ) item FROM radar_events e WHERE e.start_date >= $2::date ORDER BY e.importance_score DESC,e.start_date DESC LIMIT 5
		 ) x),'[]'::jsonb),
		 'forecast_changes',COALESCE((SELECT jsonb_agg(jsonb_build_object('forecast_id',f.id,'ref',f.ref,'title',f.title,'domain',f.domain,'status',u.status,
		   'previous_confidence',u.previous_confidence,'confidence',u.confidence,'delta',u.confidence-COALESCE(u.previous_confidence,u.confidence),'reason',u.reason,'changed_at',u.created_at)
		   ORDER BY abs(u.confidence-COALESCE(u.previous_confidence,u.confidence)) DESC)
		   FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id WHERE u.created_at >= $2::timestamptz AND u.previous_confidence IS NOT NULL),'[]'::jsonb),
		 'latest_report',(SELECT jsonb_build_object('id',id,'ref',ref,'title',title,'week_ending',week_ending,'executive_summary',executive_summary,'published_at',published_at)
		   FROM radar_weekly_reports ORDER BY week_ending DESC LIMIT 1)
		)`, periodOrDefault(period), since)
}

func periodOrDefault(period string) string {
	if period == "" {
		return "7d"
	}
	return period
}

func (s *Store) RadarEvents(ctx context.Context, filter RadarFilter) (json.RawMessage, error) {
	if err := radarPage(&filter); err != nil {
		return nil, err
	}
	return s.radarJSON(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY x.importance_score DESC,x.start_date DESC),'[]'::jsonb) FROM (
	 SELECT e.id,e.ref,e.slug,e.title,e.summary,e.fact_summary,e.analysis,e.domain,e.subdomain,e.event_type,e.start_date,e.end_date,e.status,e.classification,
	 e.countries,e.companies,e.organizations,e.technologies,e.importance_score,e.novelty_score,e.systemic_impact_score,e.confidence,e.unknowns,e.watch_next,
	 e.image_url,e.image_alt,e.image_attribution,e.image_source_url,e.image_license,e.image_kind,
	 (SELECT count(*) FROM radar_event_sources es WHERE es.event_id=e.id) source_count,
	 (SELECT jsonb_build_object('id',f.id,'ref',f.ref,'slug',f.slug,'title',f.title,'status',f.status,'confidence',f.confidence,
	   'previous_confidence',(SELECT u.previous_confidence FROM radar_forecast_updates u WHERE u.forecast_id=f.id ORDER BY u.created_at DESC LIMIT 1))
	   FROM radar_forecasts f JOIN radar_forecast_events fe ON fe.forecast_id=f.id WHERE fe.event_id=e.id ORDER BY f.impact DESC LIMIT 1) forecast,
	 e.created_at,e.updated_at
	 FROM radar_events e WHERE ($1='' OR e.domain=$1) AND ($2='' OR e.status=$2) AND ($3='' OR e.classification=$3)
	 AND ($4='' OR strpos(lower(concat_ws(' ',e.title,e.summary,e.fact_summary,e.analysis)),lower($4))>0)
	 ORDER BY e.importance_score DESC,e.start_date DESC LIMIT $5 OFFSET $6
	) x`, filter.Domain, filter.Status, filter.Classification, strings.TrimSpace(filter.Query), filter.Limit, filter.Offset)
}

func (s *Store) RadarEvent(ctx context.Context, id string) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT jsonb_build_object(
	 'id',e.id,'ref',e.ref,'slug',e.slug,'title',e.title,'summary',e.summary,'fact_summary',e.fact_summary,'analysis',e.analysis,
	 'domain',e.domain,'domain_name',d.name,'subdomain',e.subdomain,'event_type',e.event_type,'start_date',e.start_date,'end_date',e.end_date,
	 'status',e.status,'classification',e.classification,'countries',e.countries,'companies',e.companies,'organizations',e.organizations,'technologies',e.technologies,
	 'importance_score',e.importance_score,'novelty_score',e.novelty_score,'systemic_impact_score',e.systemic_impact_score,'confidence',e.confidence,
	 'unknowns',e.unknowns,'watch_next',e.watch_next,'created_at',e.created_at,'updated_at',e.updated_at,
	 'image_url',e.image_url,'image_alt',e.image_alt,'image_attribution',e.image_attribution,'image_source_url',e.image_source_url,'image_license',e.image_license,'image_kind',e.image_kind,
	 'sources',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',s.id,'publisher',s.publisher,'url',s.url,'headline',s.headline,'author',s.author,
	   'publication_date',s.publication_date,'retrieved_at',s.retrieved_at,'source_type',s.source_type,'credibility_class',s.credibility_class,
	   'primary_or_secondary',s.primary_or_secondary,'independence_group',s.independence_group,'archive_hash',s.archive_hash,'quoted_fact',es.quoted_fact)
	   ORDER BY s.credibility_class,s.publication_date DESC) FROM radar_event_sources es JOIN radar_sources s ON s.id=es.source_id WHERE es.event_id=e.id),'[]'::jsonb),
	 'signals',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',s.id,'ref',s.ref,'slug',s.slug,'title',s.title,'description',s.description,'strength',s.strength,
	   'direction',s.direction,'novelty',s.novelty,'confidence',s.confidence,'last_updated',s.last_updated))
	   FROM radar_signal_events se JOIN radar_signals s ON s.id=se.signal_id WHERE se.event_id=e.id),'[]'::jsonb),
	 'forecasts',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',f.id,'ref',f.ref,'slug',f.slug,'title',f.title,'statement',f.statement,'status',f.status,
	   'confidence',f.confidence,'time_horizon',f.time_horizon,'target_date',f.target_date))
	   FROM radar_forecast_events fe JOIN radar_forecasts f ON f.id=fe.forecast_id WHERE fe.event_id=e.id),'[]'::jsonb),
	 'related_events',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',r.id,'ref',r.ref,'slug',r.slug,'title',r.title,'start_date',r.start_date,'classification',r.classification)
	   ORDER BY r.start_date DESC) FROM (SELECT * FROM radar_events WHERE domain=e.domain AND id<>e.id ORDER BY start_date DESC LIMIT 6) r),'[]'::jsonb)
	) FROM radar_events e JOIN radar_domains d ON d.slug=e.domain WHERE e.id=$1 OR e.ref=$1 OR e.slug=$1`, id)
}

func (s *Store) RadarForecasts(ctx context.Context, filter RadarFilter) (json.RawMessage, error) {
	if err := radarPage(&filter); err != nil {
		return nil, err
	}
	return s.radarJSON(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY x.impact DESC,x.confidence DESC),'[]'::jsonb) FROM (
	 SELECT f.id,f.ref,f.slug,f.title,f.statement,f.domain,f.time_horizon,f.target_date,f.confidence,f.status,f.impact,f.assumptions,
	 f.falsification_conditions,f.confirmation_conditions,f.final_outcome,f.created_at,f.updated_at,
	 (SELECT u.previous_confidence FROM radar_forecast_updates u WHERE u.forecast_id=f.id ORDER BY u.created_at DESC LIMIT 1) previous_confidence,
	 (SELECT count(*) FROM radar_forecast_evidence e WHERE e.forecast_id=f.id AND e.stance='supports') evidence_for_count,
	 (SELECT count(*) FROM radar_forecast_evidence e WHERE e.forecast_id=f.id AND e.stance='contradicts') evidence_against_count
	 FROM radar_forecasts f WHERE ($1='' OR f.domain=$1) AND ($2='' OR f.status=$2) AND ($3='' OR f.time_horizon=$3)
	 AND ($4='' OR strpos(lower(concat_ws(' ',f.title,f.statement)),lower($4))>0)
	 ORDER BY f.impact DESC,f.confidence DESC LIMIT $5 OFFSET $6
	) x`, filter.Domain, filter.Status, filter.Horizon, strings.TrimSpace(filter.Query), filter.Limit, filter.Offset)
}

func (s *Store) RadarForecast(ctx context.Context, id string) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT jsonb_build_object(
	 'id',f.id,'ref',f.ref,'slug',f.slug,'title',f.title,'statement',f.statement,'domain',f.domain,'domain_name',d.name,'time_horizon',f.time_horizon,
	 'target_date',f.target_date,'confidence',f.confidence,'status',f.status,'impact',f.impact,'assumptions',f.assumptions,
	 'falsification_conditions',f.falsification_conditions,'confirmation_conditions',f.confirmation_conditions,'final_outcome',f.final_outcome,
	 'created_at',f.created_at,'updated_at',f.updated_at,
	 'history',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',u.id,'previous_confidence',u.previous_confidence,'confidence',u.confidence,'status',u.status,
	   'reason',u.reason,'opposing_evidence',u.opposing_evidence,'created_at',u.created_at) ORDER BY u.created_at) FROM radar_forecast_updates u WHERE u.forecast_id=f.id),'[]'::jsonb),
	 'evidence',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',e.id,'stance',e.stance,'claim',e.claim,'quality_score',e.quality_score,
	   'independence_group',e.independence_group,'source_id',e.source_id,'event_id',e.event_id,'publisher',s.publisher,'source_url',s.url,'created_at',e.created_at)
	   ORDER BY e.stance,e.quality_score DESC) FROM radar_forecast_evidence e LEFT JOIN radar_sources s ON s.id=e.source_id WHERE e.forecast_id=f.id),'[]'::jsonb),
	 'events',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',e.id,'ref',e.ref,'slug',e.slug,'title',e.title,'start_date',e.start_date,'classification',e.classification,
	   'importance_score',e.importance_score)) FROM radar_forecast_events fe JOIN radar_events e ON e.id=fe.event_id WHERE fe.forecast_id=f.id),'[]'::jsonb),
	 'signals',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',s.id,'ref',s.ref,'slug',s.slug,'title',s.title,'direction',s.direction,'strength',s.strength,'confidence',s.confidence))
	   FROM radar_forecast_signals fs JOIN radar_signals s ON s.id=fs.signal_id WHERE fs.forecast_id=f.id),'[]'::jsonb),
	 'trends',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',t.id,'ref',t.ref,'slug',t.slug,'title',t.title,'status',t.status,'velocity',t.velocity,'confidence',t.confidence))
	   FROM radar_forecast_trends ft JOIN radar_trends t ON t.id=ft.trend_id WHERE ft.forecast_id=f.id),'[]'::jsonb),
	 'outcome',(SELECT to_jsonb(o) FROM radar_forecast_outcomes o WHERE o.forecast_id=f.id)
	) FROM radar_forecasts f JOIN radar_domains d ON d.slug=f.domain WHERE f.id=$1 OR f.ref=$1 OR f.slug=$1`, id)
}

func (s *Store) RadarForecastHistory(ctx context.Context, id string) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('id',u.id,'forecast_id',u.forecast_id,'previous_confidence',u.previous_confidence,
	 'confidence',u.confidence,'status',u.status,'reason',u.reason,'opposing_evidence',u.opposing_evidence,'created_at',u.created_at) ORDER BY u.created_at),'[]'::jsonb)
	 FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id WHERE f.id=$1 OR f.ref=$1 OR f.slug=$1`, id)
}

func (s *Store) RadarTimeline(ctx context.Context, filter RadarFilter) (json.RawMessage, error) {
	if err := radarPage(&filter); err != nil {
		return nil, err
	}
	return s.radarJSON(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY x.start_date DESC,x.importance_score DESC),'[]'::jsonb) FROM (
	 SELECT e.id,e.ref,e.slug,e.title,e.summary,e.domain,e.event_type,e.start_date,e.status,e.classification,e.importance_score,e.confidence,
	 (SELECT count(*) FROM radar_event_sources es WHERE es.event_id=e.id) source_count
	 FROM radar_events e WHERE ($1='' OR e.domain=$1) AND ($2='' OR e.status=$2)
	 AND ($3='' OR strpos(lower(concat_ws(' ',e.title,e.summary,e.event_type)),lower($3))>0)
	 ORDER BY e.start_date DESC,e.importance_score DESC LIMIT $4 OFFSET $5
	) x`, filter.Domain, filter.Status, strings.TrimSpace(filter.Query), filter.Limit, filter.Offset)
}

func (s *Store) RadarChanges(ctx context.Context, period string) (json.RawMessage, error) {
	since, err := radarSince(period, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return s.radarJSON(ctx, `SELECT jsonb_build_object(
	 'period',$1::text,'since',$2::timestamptz,'generated_at',now(),
	 'new',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.changed_at DESC) FROM (SELECT f.id,f.ref,f.slug,f.title,f.domain,u.status,u.previous_confidence,u.confidence,
	   u.confidence-COALESCE(u.previous_confidence,u.confidence) delta,u.reason,u.opposing_evidence,u.created_at changed_at FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id
	   WHERE u.created_at >= $2::timestamptz AND u.status='new') x),'[]'::jsonb),
	 'strengthened',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.delta DESC) FROM (SELECT f.id,f.ref,f.slug,f.title,f.domain,u.status,u.previous_confidence,u.confidence,
	   u.confidence-COALESCE(u.previous_confidence,u.confidence) delta,u.reason,u.opposing_evidence,u.created_at changed_at FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id
	   WHERE u.created_at >= $2::timestamptz AND u.status IN ('strengthening','strongly_strengthening')) x),'[]'::jsonb),
	 'weakened',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.delta) FROM (SELECT f.id,f.ref,f.slug,f.title,f.domain,u.status,u.previous_confidence,u.confidence,
	   u.confidence-COALESCE(u.previous_confidence,u.confidence) delta,u.reason,u.opposing_evidence,u.created_at changed_at FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id
	   WHERE u.created_at >= $2::timestamptz AND u.status IN ('weakening','strongly_weakening')) x),'[]'::jsonb),
	 'invalidated',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.changed_at DESC) FROM (SELECT f.id,f.ref,f.slug,f.title,f.domain,u.status,u.previous_confidence,u.confidence,
	   u.confidence-COALESCE(u.previous_confidence,u.confidence) delta,u.reason,u.opposing_evidence,u.created_at changed_at FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id
	   WHERE u.created_at >= $2::timestamptz AND u.status='invalidated') x),'[]'::jsonb),
	 'confirmed',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.changed_at DESC) FROM (SELECT f.id,f.ref,f.slug,f.title,f.domain,u.status,u.previous_confidence,u.confidence,
	   u.confidence-COALESCE(u.previous_confidence,u.confidence) delta,u.reason,u.opposing_evidence,u.created_at changed_at FROM radar_forecast_updates u JOIN radar_forecasts f ON f.id=u.forecast_id
	   WHERE u.created_at >= $2::timestamptz AND u.status='confirmed') x),'[]'::jsonb),
	 'surprises',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',e.id,'ref',e.ref,'slug',e.slug,'title',e.title,'domain',e.domain,'start_date',e.start_date,
	   'novelty_score',e.novelty_score,'importance_score',e.importance_score,'classification',e.classification) ORDER BY e.novelty_score DESC)
	   FROM radar_events e WHERE e.start_date >= $2::date AND e.novelty_score >= 80),'[]'::jsonb)
	)`, periodOrDefault(period), since)
}

func (s *Store) RadarWeeklyReport(ctx context.Context, id string) (json.RawMessage, error) {
	where := "WHERE id=$1 OR ref=$1"
	if id == "latest" || id == "" {
		where = ""
	}
	return s.radarJSON(ctx, `SELECT to_jsonb(r) FROM radar_weekly_reports r `+where+` ORDER BY week_ending DESC LIMIT 1`, func() []any {
		if where == "" {
			return nil
		}
		return []any{id}
	}()...)
}

func (s *Store) RadarWeeklyReports(ctx context.Context) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('id',id,'ref',ref,'week_ending',week_ending,'title',title,'executive_summary',executive_summary,'published_at',published_at)
	 ORDER BY week_ending DESC),'[]'::jsonb) FROM radar_weekly_reports`)
}

func (s *Store) RadarTopic(ctx context.Context, slug string) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT jsonb_build_object(
	 'domain',to_jsonb(d),
	 'events',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',e.id,'ref',e.ref,'slug',e.slug,'title',e.title,'summary',e.summary,'start_date',e.start_date,
	  'status',e.status,'classification',e.classification,'importance_score',e.importance_score,'confidence',e.confidence) ORDER BY e.importance_score DESC) FROM radar_events e WHERE e.domain=d.slug),'[]'::jsonb),
	 'signals',COALESCE((SELECT jsonb_agg(to_jsonb(s) ORDER BY s.strength DESC) FROM radar_signals s WHERE s.domain=d.slug),'[]'::jsonb),
	 'trends',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.velocity DESC) FROM radar_trends t WHERE t.domain=d.slug),'[]'::jsonb),
	 'forecasts',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',f.id,'ref',f.ref,'slug',f.slug,'title',f.title,'statement',f.statement,'status',f.status,
	  'confidence',f.confidence,'target_date',f.target_date,'time_horizon',f.time_horizon,'impact',f.impact) ORDER BY f.impact DESC) FROM radar_forecasts f WHERE f.domain=d.slug),'[]'::jsonb)
	) FROM radar_domains d WHERE d.slug=$1`, slug)
}
