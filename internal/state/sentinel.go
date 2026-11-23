package state

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SentinelFacts are the raw signals the sentinel's rules evaluate. Each list
// is bounded and limited to a recent window.
type SentinelFacts struct {
	DeniedApprovals  []SignalRow
	DevicePolicy     []SignalRow
	RateLimited      []SignalRow
	AuthBursts       []SignalRow
	TokenOrigins     []SignalRow
	HoneytokenTrips  []SignalRow
	AuthorityChanges []SignalRow
	FirewallBursts   []SignalRow
	BudgetBreaches   []SignalRow
	StaleDevices     []SignalRow
	Exhaustions      []SignalRow
	RunawayRuns      []SignalRow
	RepeatedCalls    []SignalRow
	RetryStorms      []SignalRow
	CostSpikes       []SignalRow
	RejectChains     []SignalRow
	ActiveRuns       int
	MaxJobs          int
}

// SignalRow is one candidate observation: a stable key for the fingerprint,
// the subject, an optional run, a count or amount, and supporting detail.
type SignalRow struct {
	Key         string
	SubjectType string
	SubjectID   string
	RunID       string
	Count       int
	Amount      float64
	Detail      string
	At          time.Time
}

func (s *Store) SentinelFacts(ctx context.Context) (SentinelFacts, error) {
	var facts SentinelFacts
	err := s.tx(ctx, func(tx pgx.Tx) error {
		const org = "organization_id=jarvis_current_organization()"
		settings := DefaultSettings()
		_ = tx.QueryRow(ctx, "SELECT max_jobs FROM organization_settings WHERE "+org).Scan(&settings.MaxJobs)
		facts.MaxJobs = settings.MaxJobs
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM runs WHERE "+org+" AND status IN ('queued','running','waiting_provider')").Scan(&facts.ActiveRuns); err != nil {
			return err
		}
		queries := []struct {
			target *[]SignalRow
			sql    string
		}{
			{&facts.DeniedApprovals, `SELECT id,'approval',id,COALESCE(split_part(operation_key,'/',2),''),1,0,action||' on '||resource_id||': '||left(proposal::text,300),COALESCE(decided_at,updated_at)
			 FROM approvals WHERE ` + org + ` AND status='denied' AND updated_at>now()-interval '7 days'`},
			{&facts.DevicePolicy, `SELECT id,'device',device_id,COALESCE(NULLIF(split_part(idempotency_key,'/',2),''),''),1,0,action||': '||left(error,300),COALESCE(finished_at,updated_at)
			 FROM device_jobs WHERE ` + org + ` AND status='failed' AND updated_at>now()-interval '7 days'
			 AND (error ILIKE '%allowlist%' OR error ILIKE '%outside%' OR error ILIKE '%denied%' OR error ILIKE '%not permitted%')`},
			{&facts.RateLimited, `SELECT record_id||':'||to_char(date_trunc('day',max(created_at)),'YYYY-MM-DD'),'principal',record_id,'',count(*)::int,0,'rate-limited '||count(*)||' times in 24 hours',max(created_at)
			 FROM events WHERE ` + org + ` AND type='rate_limit.rejected' AND created_at>now()-interval '24 hours' GROUP BY record_id HAVING count(*)>=10`},
			{&facts.BudgetBreaches, `SELECT record_id,'budget',COALESCE(data->>'limit',''),'',1,COALESCE((data->>'spent_usd')::float8,0),record_id,created_at
			 FROM events WHERE ` + org + ` AND type='budget.threshold' AND (data->>'threshold_percent')='100' AND created_at>now()-interval '31 days'`},
			{&facts.StaleDevices, `SELECT id||':'||to_char(COALESCE(last_seen_at,created_at),'YYYY-MM-DD'),'device',id,'',0,0,name||' last seen '||COALESCE(to_char(last_seen_at,'YYYY-MM-DD HH24:MI'),'never'),COALESCE(last_seen_at,created_at)
			 FROM devices WHERE ` + org + ` AND status='active' AND COALESCE(last_seen_at,created_at)<now()-interval '24 hours'`},
			{&facts.Exhaustions, `SELECT record_id||':'||to_char(created_at,'YYYY-MM-DD"T"HH24'),'run',COALESCE(run_id,''),COALESCE(run_id,''),1,0,left(COALESCE(data->>'reason',''),300),created_at
			 FROM events WHERE ` + org + ` AND type='provider.exhausted' AND created_at>now()-interval '24 hours'`},
			{&facts.RunawayRuns, `SELECT r.id,'run',r.id,r.id,count(j.*)::int,0,left(r.message,200),max(j.created_at)
			 FROM runs r JOIN jobs j ON j.run_id=r.id WHERE r.` + org + ` AND r.created_at>now()-interval '7 days' GROUP BY r.id HAVING count(j.*)>=GREATEST(3,($1*0.8)::int)`},
			{&facts.RepeatedCalls, `SELECT g.job_id||':'||(o->>'name')||':'||md5(o->>'arguments'),'job',g.job_id,g.run_id,count(*)::int,0,(o->>'name')||' '||left(o->>'arguments',200),max(g.created_at)
			 FROM generations g, jsonb_array_elements(COALESCE(g.response->'output','[]')) o
			 WHERE g.` + org + ` AND g.job_id IS NOT NULL AND g.created_at>now()-interval '7 days' AND o->>'type'='function_call'
			 GROUP BY g.job_id,g.run_id,o->>'name',o->>'arguments' HAVING count(*)>=3`},
			{&facts.RetryStorms, `SELECT model_ref||':'||to_char(date_trunc('hour',now()),'YYYY-MM-DD"T"HH24'),'model',model_ref,'',count(*)::int,0,count(*)||' failed attempts in the last hour',max(created_at)
			 FROM job_attempts WHERE ` + org + ` AND created_at>now()-interval '1 hour' AND status IN ('failed','interrupted') AND model_ref<>'' AND NOT starts_with(error,'budget')
			 GROUP BY model_ref HAVING count(*)>=10`},
			{&facts.CostSpikes, `WITH costs AS (SELECT run_id,sum(cost_usd)::float8 cost,max(created_at) at FROM job_attempts WHERE ` + org + ` AND created_at>now()-interval '7 days' GROUP BY run_id),
			 median AS (SELECT COALESCE(percentile_cont(.5) WITHIN GROUP (ORDER BY cost),0) m FROM costs)
			 SELECT c.run_id,'run',c.run_id,c.run_id,0,c.cost,'run cost $'||round(c.cost::numeric,4)||' vs median $'||round(m.m::numeric,4),c.at FROM costs c,median m WHERE c.cost>GREATEST(1,5*m.m)`},
			{&facts.RejectChains, `SELECT p.run_id,'run',p.run_id,p.run_id,count(*)::int,0,count(*)||' critic rejections',max(c.created_at)
			 FROM jobs c JOIN jobs p ON p.id=c.parent_job_id JOIN results r ON r.job_id=c.id
			 WHERE c.` + org + ` AND c.created_at>now()-interval '7 days' AND r.report->>'verdict'='reject' GROUP BY p.run_id HAVING count(*)>=3`},
		}
		for _, q := range queries {
			var rows pgx.Rows
			var err error
			if q.target == &facts.RunawayRuns {
				rows, err = tx.Query(ctx, q.sql, facts.MaxJobs)
			} else {
				rows, err = tx.Query(ctx, q.sql)
			}
			if err != nil {
				return err
			}
			for rows.Next() {
				var r SignalRow
				if err = rows.Scan(&r.Key, &r.SubjectType, &r.SubjectID, &r.RunID, &r.Count, &r.Amount, &r.Detail, &r.At); err != nil {
					rows.Close()
					return err
				}
				*q.target = append(*q.target, r)
			}
			rows.Close()
			if err = rows.Err(); err != nil {
				return err
			}
		}
		if err := s.cyberguardFacts(ctx, tx, &facts); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO organization_settings(sentinel_scanned_at) VALUES(now())
		 ON CONFLICT (organization_id) DO UPDATE SET sentinel_scanned_at=now()`)
		return err
	})
	return facts, normalize(err)
}

// SentinelScannedAt reports the last completed sentinel scan.
func (s *Store) SentinelScannedAt(ctx context.Context) (*time.Time, error) {
	var at *time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "SELECT sentinel_scanned_at FROM organization_settings WHERE organization_id=jarvis_current_organization()").Scan(&at)
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	})
	return at, normalize(err)
}

// FindingCounts counts open and acknowledged findings by kind and severity.
func (s *Store) FindingCounts(ctx context.Context) (map[string]map[string]int, error) {
	counts := map[string]map[string]int{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT kind,severity,count(*) FROM security_findings WHERE organization_id=jarvis_current_organization() AND status<>'resolved' GROUP BY 1,2")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, severity string
			var n int
			if err = rows.Scan(&kind, &severity, &n); err != nil {
				return err
			}
			if counts[kind] == nil {
				counts[kind] = map[string]int{}
			}
			counts[kind][severity] = n
		}
		return rows.Err()
	})
	return counts, normalize(err)
}

// TrustFacts are per-identity outcome counts over 30 days for the trust and
// risk model.
type TrustFacts struct {
	Roles   map[string]IdentityFacts `json:"roles"`
	Devices map[string]IdentityFacts `json:"devices"`
	Runs    IdentityFacts            `json:"runs"`
}

type IdentityFacts struct {
	Total          int     `json:"total"`
	Completed      int     `json:"completed"`
	Failed         int     `json:"failed"`
	Scored         int     `json:"scored"`
	ScoreSum       float64 `json:"score_sum"`
	Overturned     int     `json:"overturned"`
	DeniedActions  int     `json:"denied_actions"`
	FirewallHits   int     `json:"firewall_hits"`
	OpenFindings   int     `json:"open_findings"`
	SevereFindings int     `json:"severe_findings"`
}

func (s *Store) TrustFacts(ctx context.Context) (TrustFacts, error) {
	facts := TrustFacts{Roles: map[string]IdentityFacts{}, Devices: map[string]IdentityFacts{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		const org = "organization_id=jarvis_current_organization()"
		rows, err := tx.Query(ctx, `SELECT j.assigned_role,count(*),count(*) FILTER (WHERE j.status='completed'),count(*) FILTER (WHERE j.status='failed'),
		 count(CASE WHEN cr.ruling='overturned' THEN cr.score::float8 ELSE sc.score END),
		 COALESCE(sum(CASE WHEN cr.ruling='overturned' THEN cr.score::float8 ELSE sc.score END),0)::float8,
		 count(*) FILTER (WHERE cr.ruling='overturned')
		 FROM jobs j
		 LEFT JOIN LATERAL (SELECT (res.report->>'score')::float8 score FROM jobs c JOIN results res ON res.job_id=c.id
		  WHERE c.parent_job_id=j.id AND c.assigned_role='critic' AND jsonb_typeof(res.report->'score')='number' ORDER BY c.created_at DESC LIMIT 1) sc ON true
		 LEFT JOIN court_rulings cr ON cr.organization_id=j.organization_id AND cr.job_id=j.id
		 WHERE j.`+org+` AND j.created_at>now()-interval '30 days' AND j.status IN ('completed','failed') GROUP BY 1`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var role string
			var f IdentityFacts
			if err = rows.Scan(&role, &f.Total, &f.Completed, &f.Failed, &f.Scored, &f.ScoreSum, &f.Overturned); err != nil {
				rows.Close()
				return err
			}
			facts.Roles[role] = f
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT j.assigned_role,count(*) FROM approvals a JOIN jobs j ON starts_with(a.operation_key,'jarvis/'||j.run_id||'/'||j.step||'/')
		 WHERE a.`+org+` AND a.status='denied' AND a.created_at>now()-interval '30 days' GROUP BY 1`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var role string
			var n int
			if err = rows.Scan(&role, &n); err != nil {
				rows.Close()
				return err
			}
			f := facts.Roles[role]
			f.DeniedActions = n
			facts.Roles[role] = f
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT subject_type,subject_id,count(*) FILTER (WHERE kind='firewall'),count(*),count(*) FILTER (WHERE severity IN ('high','critical'))
		 FROM security_findings WHERE `+org+` AND status<>'resolved' AND subject_type IN ('role','device') GROUP BY 1,2`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var kind, id string
			var firewall, open, severe int
			if err = rows.Scan(&kind, &id, &firewall, &open, &severe); err != nil {
				rows.Close()
				return err
			}
			target := facts.Roles
			if kind == "device" {
				target = facts.Devices
			}
			f := target[id]
			f.FirewallHits, f.OpenFindings, f.SevereFindings = firewall, open, severe
			target[id] = f
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT device_id,count(*),count(*) FILTER (WHERE status='completed'),count(*) FILTER (WHERE status IN ('failed','canceled'))
		 FROM device_jobs WHERE `+org+` AND created_at>now()-interval '30 days' GROUP BY 1`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var total, completed, failed int
			if err = rows.Scan(&id, &total, &completed, &failed); err != nil {
				rows.Close()
				return err
			}
			f := facts.Devices[id]
			f.Total, f.Completed, f.Failed = total, completed, failed
			facts.Devices[id] = f
		}
		rows.Close()
		return tx.QueryRow(ctx, "SELECT count(*),count(*) FILTER (WHERE status='completed'),count(*) FILTER (WHERE status='failed') FROM runs WHERE "+org+" AND created_at>now()-interval '30 days' AND status IN ('completed','failed')").
			Scan(&facts.Runs.Total, &facts.Runs.Completed, &facts.Runs.Failed)
	})
	return facts, normalize(err)
}

// DaySpend is one UTC day's model spend.
type DaySpend struct {
	Day string  `json:"day"`
	USD float64 `json:"usd"`
}

func (s *Store) DailySpend(ctx context.Context, days int) ([]DaySpend, error) {
	spend := []DaySpend{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT to_char(d,'YYYY-MM-DD'),COALESCE((SELECT sum(cost_usd) FROM job_attempts a WHERE a.organization_id=jarvis_current_organization()
		 AND a.created_at>=d AND a.created_at<d+interval '1 day'),0)::float8
		 FROM generate_series(date_trunc('day',now(),'UTC')-make_interval(days=>$1-1),date_trunc('day',now(),'UTC'),interval '1 day') d ORDER BY d`, days)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d DaySpend
			if err = rows.Scan(&d.Day, &d.USD); err != nil {
				return err
			}
			spend = append(spend, d)
		}
		return rows.Err()
	})
	return spend, normalize(err)
}

// CallsPerRun is the mean number of completed model calls per run, by role,
// over 30 days.
func (s *Store) CallsPerRun(ctx context.Context) (map[string]float64, error) {
	calls := map[string]float64{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT g.role,count(*)::float8/NULLIF((SELECT count(DISTINCT run_id) FROM job_attempts WHERE organization_id=jarvis_current_organization() AND status='completed' AND created_at>now()-interval '30 days'),0)
		 FROM job_attempts a JOIN generations g ON g.run_id=a.run_id AND g.step=a.step
		 WHERE a.organization_id=jarvis_current_organization() AND a.status='completed' AND a.created_at>now()-interval '30 days' GROUP BY g.role`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var role string
			var mean *float64
			if err = rows.Scan(&role, &mean); err != nil {
				return err
			}
			if mean != nil {
				calls[role] = *mean
			}
		}
		return rows.Err()
	})
	return calls, normalize(err)
}

// ToolUse summarizes how one tool was called over 30 days.
type ToolUse struct {
	Calls      int
	LastCalled *time.Time
	Findings   int
}

// ToolUsage counts function calls models made, by tool name, and open
// findings that name the tool.
func (s *Store) ToolUsage(ctx context.Context) (map[string]ToolUse, error) {
	usage := map[string]ToolUse{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o->>'name',count(*),max(g.updated_at) FROM generations g, jsonb_array_elements(COALESCE(g.response->'output','[]')) o
		 WHERE g.organization_id=jarvis_current_organization() AND g.created_at>now()-interval '30 days' AND o->>'type'='function_call' GROUP BY 1`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var name string
			var u ToolUse
			if err = rows.Scan(&name, &u.Calls, &u.LastCalled); err != nil {
				rows.Close()
				return err
			}
			usage[name] = u
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT evidence->>'tool',count(*) FROM security_findings WHERE organization_id=jarvis_current_organization() AND status<>'resolved' AND evidence ? 'tool' GROUP BY 1`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var n int
			if err = rows.Scan(&name, &n); err != nil {
				return err
			}
			u := usage[name]
			u.Findings = n
			usage[name] = u
		}
		return rows.Err()
	})
	return usage, normalize(err)
}
