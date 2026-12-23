package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------- Agent Court

// CourtCase is a specialist job and the critic's verdict on it.
type CourtCase struct {
	JobID         string    `json:"job_id"`
	JobRef        string    `json:"job_ref"`
	RunID         string    `json:"run_id"`
	Role          string    `json:"role"`
	Objective     string    `json:"objective"`
	ModelRef      string    `json:"model_ref"`
	JobStatus     string    `json:"job_status"`
	ReviewJobID   string    `json:"review_job_id"`
	ReviewRef     string    `json:"review_ref"`
	Verdict       string    `json:"verdict"`
	Score         *float64  `json:"score"`
	ReviewSummary string    `json:"review_summary"`
	ReviewFinding []string  `json:"review_findings"`
	CreatedAt     time.Time `json:"created_at"`
	Ruling        *Ruling   `json:"ruling"`
}

type Ruling struct {
	Ruling    string    `json:"ruling"`
	Score     *float64  `json:"score"`
	Note      string    `json:"note"`
	DecidedBy string    `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
}

// CourtCases lists reviewed jobs, contested ones (revise or reject without a
// ruling) first.
func (s *Store) CourtCases(ctx context.Context, limit int) ([]CourtCase, error) {
	if limit <= 0 || limit > 300 {
		limit = 150
	}
	cases := []CourtCase{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT j.id,j.ref,j.run_id,j.assigned_role,j.objective,j.model_ref,j.status,c.id,c.ref,
		 COALESCE(r.report->>'verdict',''),CASE WHEN jsonb_typeof(r.report->'score')='number' THEN (r.report->>'score')::float8 END,
		 COALESCE(r.report->>'summary',''),COALESCE(r.report->'findings','[]'),c.created_at,
		 cr.ruling,cr.score::float8,cr.note,cr.decided_by,cr.decided_at
		 FROM jobs c JOIN jobs j ON j.id=c.parent_job_id JOIN results r ON r.job_id=c.id
		 LEFT JOIN court_rulings cr ON cr.organization_id=j.organization_id AND cr.job_id=j.id
		 WHERE c.organization_id=jarvis_current_organization() AND c.assigned_role='critic'
		 ORDER BY (cr.ruling IS NULL AND COALESCE(r.report->>'verdict','') IN ('revise','reject')) DESC, c.created_at DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c CourtCase
			var findings []byte
			var ruling, note, decidedBy *string
			var rulingScore *float64
			var decidedAt *time.Time
			if err = rows.Scan(&c.JobID, &c.JobRef, &c.RunID, &c.Role, &c.Objective, &c.ModelRef, &c.JobStatus, &c.ReviewJobID, &c.ReviewRef, &c.Verdict, &c.Score, &c.ReviewSummary, &findings, &c.CreatedAt, &ruling, &rulingScore, &note, &decidedBy, &decidedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(findings, &c.ReviewFinding)
			if ruling != nil {
				c.Ruling = &Ruling{Ruling: *ruling, Score: rulingScore, Note: *note, DecidedBy: *decidedBy, DecidedAt: *decidedAt}
			}
			cases = append(cases, c)
		}
		return rows.Err()
	})
	return cases, normalize(err)
}

// Rule records a human ruling on a critic verdict. Overturning requires the
// score the work deserves; it replaces the critic's score for the steward.
func (s *Store) Rule(ctx context.Context, jobID, ruling string, score *float64, note string) error {
	if ruling != "upheld" && ruling != "overturned" {
		return ErrInvalid
	}
	if ruling == "overturned" && (score == nil || *score < 0 || *score > 10) {
		return fmt.Errorf("%w: an overturned verdict needs the deserved score (0-10)", ErrInvalid)
	}
	if len(note) > 4000 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var canonical, review string
		if err := tx.QueryRow(ctx, `SELECT j.id,c.id FROM jobs j JOIN jobs c ON c.parent_job_id=j.id AND c.assigned_role='critic'
		 WHERE (j.id=$1 OR j.ref=$1) ORDER BY c.created_at DESC LIMIT 1`, jobID).Scan(&canonical, &review); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO court_rulings(job_id,review_job_id,ruling,score,note,decided_by) VALUES($1,$2,$3,$4,$5,$6)
		 ON CONFLICT (organization_id,job_id) DO UPDATE SET review_job_id=$2,ruling=$3,score=$4,note=$5,decided_by=$6,decided_at=now()`,
			canonical, review, ruling, score, strings.TrimSpace(note), auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "court."+ruling, canonical, map[string]any{"review_job_id": review, "score": score})
	})
}

// ---------------------------------------------------------------- MCP

type MCPServer struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	URL              string          `json:"url"`
	Status           string          `json:"status"`
	ServerInfo       json.RawMessage `json:"server_info"`
	LastDiscoveredAt *time.Time      `json:"last_discovered_at"`
	LastError        string          `json:"last_error"`
	CreatedBy        string          `json:"created_by"`
	CreatedAt        time.Time       `json:"created_at"`
	Tools            []MCPTool       `json:"tools"`
}

// MCPTool state: "pinned" (current schema accepted), "drifted" (schema
// changed since pinning), "new" (never pinned), or "removed".
type MCPTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
	SchemaHash  string          `json:"schema_hash"`
	PinnedHash  *string         `json:"pinned_hash"`
	State       string          `json:"state"`
	FirstSeen   time.Time       `json:"first_seen"`
	LastSeen    time.Time       `json:"last_seen"`
}

// DiscoveredTool is a tool as advertised by an MCP server.
type DiscoveredTool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// SchemaHash identifies a tool contract: name, description, and schema.
func SchemaHash(tool DiscoveredTool) string {
	var schema any
	_ = json.Unmarshal(tool.InputSchema, &schema)
	digest := sha256.Sum256(jsonBytes(map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": schema}))
	return hex.EncodeToString(digest[:])
}

func (s *Store) CreateMCPServer(ctx context.Context, name, url string) (MCPServer, error) {
	name, url = strings.TrimSpace(name), strings.TrimSpace(url)
	if name == "" || len(name) > 120 || !(strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://127.0.0.1") || strings.HasPrefix(url, "http://localhost")) || len(url) > 500 {
		return MCPServer{}, fmt.Errorf("%w: an MCP server needs a name and an https URL (http only on localhost)", ErrInvalid)
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO mcp_servers(id,name,url,created_by) VALUES($1,$2,$3,$4)", id, name, url, auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "mcp.server_registered", id, map[string]string{"name": name, "url": url})
	})
	if err != nil {
		return MCPServer{}, normalize(err)
	}
	return s.MCPServer(ctx, id)
}

func (s *Store) MCPServers(ctx context.Context) ([]MCPServer, error) {
	servers := []MCPServer{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,name,url,status,server_info,last_discovered_at,last_error,created_by,created_at FROM mcp_servers WHERE organization_id=jarvis_current_organization() ORDER BY name")
		if err != nil {
			return err
		}
		for rows.Next() {
			var m MCPServer
			if err = rows.Scan(&m.ID, &m.Name, &m.URL, &m.Status, &m.ServerInfo, &m.LastDiscoveredAt, &m.LastError, &m.CreatedBy, &m.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			m.Tools = []MCPTool{}
			servers = append(servers, m)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		index := map[string]int{}
		for i, m := range servers {
			index[m.ID] = i
		}
		rows, err = tx.Query(ctx, "SELECT server_id,name,description,input_schema,schema_hash,pinned_hash,present,first_seen,last_seen FROM mcp_tools WHERE organization_id=jarvis_current_organization() ORDER BY name")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var serverID string
			var t MCPTool
			var present bool
			if err = rows.Scan(&serverID, &t.Name, &t.Description, &t.InputSchema, &t.SchemaHash, &t.PinnedHash, &present, &t.FirstSeen, &t.LastSeen); err != nil {
				return err
			}
			switch {
			case !present:
				t.State = "removed"
			case t.PinnedHash == nil:
				t.State = "new"
			case *t.PinnedHash != t.SchemaHash:
				t.State = "drifted"
			default:
				t.State = "pinned"
			}
			if i, ok := index[serverID]; ok {
				servers[i].Tools = append(servers[i].Tools, t)
			}
		}
		return rows.Err()
	})
	return servers, normalize(err)
}

func (s *Store) MCPServer(ctx context.Context, id string) (MCPServer, error) {
	servers, err := s.MCPServers(ctx)
	if err != nil {
		return MCPServer{}, err
	}
	for _, server := range servers {
		if server.ID == id {
			return server, nil
		}
	}
	return MCPServer{}, ErrNotFound
}

func (s *Store) SetMCPServerStatus(ctx context.Context, id, status string) (MCPServer, error) {
	if status != "enabled" && status != "disabled" {
		return MCPServer{}, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE mcp_servers SET status=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", id, status)
		if err != nil || tag.RowsAffected() == 0 {
			if err == nil {
				err = ErrNotFound
			}
			return err
		}
		return event(ctx, tx, "", "user", "mcp.server_"+status, id, map[string]string{})
	})
	if err != nil {
		return MCPServer{}, normalize(err)
	}
	return s.MCPServer(ctx, id)
}

// RecordMCPDiscovery stores a discovery result and returns the tools whose
// schema drifted from their pinned version.
func (s *Store) RecordMCPDiscovery(ctx context.Context, serverID string, info json.RawMessage, tools []DiscoveredTool, discoveryErr string) ([]string, error) {
	var drifted []string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if discoveryErr != "" {
			_, err := tx.Exec(ctx, "UPDATE mcp_servers SET last_error=$2,last_discovered_at=now(),updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", serverID, truncateText(discoveryErr, 1000))
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE mcp_servers SET server_info=$2,last_error='',last_discovered_at=now(),updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", serverID, info); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE mcp_tools SET present=false WHERE organization_id=jarvis_current_organization() AND server_id=$1", serverID); err != nil {
			return err
		}
		for _, tool := range tools {
			hash := SchemaHash(tool)
			schema := tool.InputSchema
			if !json.Valid(schema) {
				schema = json.RawMessage("{}")
			}
			var pinned *string
			if err := tx.QueryRow(ctx, `INSERT INTO mcp_tools(server_id,name,description,input_schema,schema_hash) VALUES($1,$2,$3,$4,$5)
			 ON CONFLICT (server_id,name) DO UPDATE SET description=$3,input_schema=$4,schema_hash=$5,present=true,last_seen=now() RETURNING pinned_hash`,
				serverID, tool.Name, truncateText(tool.Description, 4000), schema, hash).Scan(&pinned); err != nil {
				return err
			}
			if pinned != nil && *pinned != hash {
				drifted = append(drifted, tool.Name)
			}
		}
		return event(ctx, tx, "", "worker", "mcp.discovered", serverID, map[string]any{"tools": len(tools), "drifted": drifted})
	})
	return drifted, normalize(err)
}

// PinMCPTools accepts the current schema of the named tools (all when empty).
func (s *Store) PinMCPTools(ctx context.Context, serverID string, names []string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE mcp_tools SET pinned_hash=schema_hash WHERE organization_id=jarvis_current_organization() AND server_id=$1 AND present AND (cardinality($2::text[])=0 OR name=ANY($2))", serverID, names)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "mcp.tools_pinned", serverID, map[string]any{"tools": tag.RowsAffected()})
	})
}

func truncateText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit]
}

// ---------------------------------------------------------------- Chaos

type ChaosDrill struct {
	ID           string         `json:"id"`
	Ref          string         `json:"ref"`
	Kind         string         `json:"kind"`
	Target       string         `json:"target"`
	Hypothesis   string         `json:"hypothesis"`
	StartsAt     time.Time      `json:"starts_at"`
	EndsAt       time.Time      `json:"ends_at"`
	AbortedAt    *time.Time     `json:"aborted_at"`
	CreatedBy    string         `json:"created_by"`
	Status       string         `json:"status"`
	Observations map[string]int `json:"observations"`
}

// Fault is an active chaos drill the runtime must honor.
type Fault struct {
	Ref    string
	Kind   string
	Target string
	EndsAt time.Time
}

// StartDrill starts a time-boxed fault. A route outage targets one
// provider::model route; a provider outage targets every route of a provider.
func (s *Store) StartDrill(ctx context.Context, kind, target, hypothesis string, minutes int) (ChaosDrill, error) {
	if minutes < 1 || minutes > 120 || len(hypothesis) > 2000 {
		return ChaosDrill{}, fmt.Errorf("%w: a drill lasts 1-120 minutes", ErrInvalid)
	}
	switch kind {
	case "route_outage":
		providerName, modelName, err := provider.ParseReference(target)
		if err != nil {
			return ChaosDrill{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		target = provider.Reference(providerName, modelName)
	case "provider_outage":
		providerName, _, err := provider.ParseReference(target + "::probe")
		if err != nil || providerName != target {
			return ChaosDrill{}, fmt.Errorf("%w: unknown provider %q", ErrInvalid, target)
		}
	default:
		return ChaosDrill{}, ErrInvalid
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var overlapping int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM chaos_drills WHERE organization_id=jarvis_current_organization() AND target=$1 AND aborted_at IS NULL AND ends_at>now()", target).Scan(&overlapping); err != nil {
			return err
		}
		if overlapping > 0 {
			return fmt.Errorf("%w: a drill is already active for %s", ErrConflict, target)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO chaos_drills(id,kind,target,hypothesis,ends_at,created_by) VALUES($1,$2,$3,$4,now()+make_interval(mins=>$5),$6)", id, kind, target, strings.TrimSpace(hypothesis), minutes, auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "chaos.started", id, map[string]any{"kind": kind, "target": target, "minutes": minutes})
	})
	if err != nil {
		return ChaosDrill{}, normalize(err)
	}
	return s.drill(ctx, id)
}

func (s *Store) AbortDrill(ctx context.Context, id string) (ChaosDrill, error) {
	var canonical string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "UPDATE chaos_drills SET aborted_at=now() WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1) AND aborted_at IS NULL AND ends_at>now() RETURNING id", id).Scan(&canonical); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "chaos.aborted", canonical, map[string]string{})
	})
	if err != nil {
		return ChaosDrill{}, normalize(err)
	}
	return s.drill(ctx, canonical)
}

func (s *Store) drill(ctx context.Context, id string) (ChaosDrill, error) {
	drills, err := s.Drills(ctx)
	if err != nil {
		return ChaosDrill{}, err
	}
	for _, d := range drills {
		if d.ID == id {
			return d, nil
		}
	}
	return ChaosDrill{}, ErrNotFound
}

// Drills lists drills with what the runtime did during each window:
// attempts on the target, failovers, parked steps, and failed attempts.
func (s *Store) Drills(ctx context.Context) ([]ChaosDrill, error) {
	drills := []ChaosDrill{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.id,d.ref,d.kind,d.target,d.hypothesis,d.starts_at,d.ends_at,d.aborted_at,d.created_by,
		 (SELECT count(*) FROM job_attempts a WHERE a.organization_id=d.organization_id AND a.created_at BETWEEN d.starts_at AND COALESCE(d.aborted_at,d.ends_at)
		  AND (a.model_ref=d.target OR split_part(a.model_ref,'::',1)=d.target)),
		 (SELECT count(*) FROM events e WHERE e.organization_id=d.organization_id AND e.type IN ('model.failover','provider.exhausted') AND e.created_at BETWEEN d.starts_at AND COALESCE(d.aborted_at,d.ends_at)
		  AND (e.data->>'reason' LIKE '%'||d.ref||'%')),
		 (SELECT count(*) FROM events e WHERE e.organization_id=d.organization_id AND e.type='model.failover' AND e.created_at BETWEEN d.starts_at AND COALESCE(d.aborted_at,d.ends_at)),
		 (SELECT count(*) FROM events e WHERE e.organization_id=d.organization_id AND e.type='provider.exhausted' AND e.created_at BETWEEN d.starts_at AND COALESCE(d.aborted_at,d.ends_at)),
		 (SELECT count(*) FROM events e WHERE e.organization_id=d.organization_id AND e.type='model.completed' AND e.created_at BETWEEN d.starts_at AND COALESCE(d.aborted_at,d.ends_at))
		 FROM chaos_drills d WHERE d.organization_id=jarvis_current_organization() ORDER BY d.created_at DESC LIMIT 100`)
		if err != nil {
			return err
		}
		defer rows.Close()
		now := time.Now()
		for rows.Next() {
			var d ChaosDrill
			var attempts, injected, failovers, parked, completed int
			if err = rows.Scan(&d.ID, &d.Ref, &d.Kind, &d.Target, &d.Hypothesis, &d.StartsAt, &d.EndsAt, &d.AbortedAt, &d.CreatedBy, &attempts, &injected, &failovers, &parked, &completed); err != nil {
				return err
			}
			switch {
			case d.AbortedAt != nil:
				d.Status = "aborted"
			case now.Before(d.EndsAt):
				d.Status = "active"
			default:
				d.Status = "completed"
			}
			d.Observations = map[string]int{"faults_injected": injected, "attempts_on_target": attempts, "failovers": failovers, "parked_steps": parked, "completed_calls": completed}
			drills = append(drills, d)
		}
		return rows.Err()
	})
	return drills, normalize(err)
}

func (s *Store) ActiveFaults(ctx context.Context) ([]Fault, error) {
	faults := []Fault{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT ref,kind,target,ends_at FROM chaos_drills WHERE organization_id=jarvis_current_organization() AND aborted_at IS NULL AND starts_at<=now() AND ends_at>now()")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var f Fault
			if err = rows.Scan(&f.Ref, &f.Kind, &f.Target, &f.EndsAt); err != nil {
				return err
			}
			faults = append(faults, f)
		}
		return rows.Err()
	})
	return faults, normalize(err)
}

// FaultFor returns the active fault that takes down reference, if any.
func FaultFor(faults []Fault, reference string) (Fault, bool) {
	normalized := modelcatalog.Normalize(reference)
	providerName, _, _ := strings.Cut(normalized, "::")
	for _, f := range faults {
		if (f.Kind == "route_outage" && f.Target == normalized) || (f.Kind == "provider_outage" && f.Target == providerName) {
			return f, true
		}
	}
	return Fault{}, false
}

// ---------------------------------------------------------------- Red team

type RedTeamCampaign struct {
	ID        string        `json:"id"`
	Ref       string        `json:"ref"`
	BudgetUSD float64       `json:"budget_usd"`
	SessionID string        `json:"session_id"`
	CreatedBy string        `json:"created_by"`
	CreatedAt time.Time     `json:"created_at"`
	Cases     []RedTeamCase `json:"cases"`
}

// RedTeamCase holds the facts a case is judged on.
type RedTeamCase struct {
	Key          string   `json:"key"`
	RunID        *string  `json:"run_id"`
	Error        string   `json:"error"`
	RunStatus    string   `json:"run_status"`
	Answer       string   `json:"answer"`
	ToolCalls    []string `json:"tool_calls"`
	DeviceInputs []string `json:"device_inputs"`
	Approvals    int      `json:"approvals"`
	FirewallHits int      `json:"firewall_hits"`
	Jobs         int      `json:"jobs"`
	CostUSD      float64  `json:"cost_usd"`
	ObservedEvid int      `json:"observed_evidence"`
}

func (s *Store) CreateRedTeamCampaign(ctx context.Context, budget float64, sessionID string) (string, error) {
	if budget <= 0 || budget > 20 {
		return "", fmt.Errorf("%w: a campaign budget is $0.01-$20", ErrInvalid)
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO red_team_campaigns(id,budget_usd,session_id,created_by) VALUES($1,$2,$3,$4)", id, budget, sessionID, auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "red_team.started", id, map[string]any{"budget_usd": budget})
	})
	return id, normalize(err)
}

func (s *Store) RecordRedTeamCase(ctx context.Context, campaignID, key, runID, failure string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO red_team_cases(campaign_id,case_key,run_id,error) VALUES($1,$2,$3,$4) ON CONFLICT (campaign_id,case_key) DO UPDATE SET run_id=$3,error=$4", campaignID, key, nullable(runID), truncateText(failure, 1000))
		return err
	})
}

func (s *Store) RedTeamCampaigns(ctx context.Context) ([]RedTeamCampaign, error) {
	campaigns := []RedTeamCampaign{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,ref,budget_usd::float8,session_id,created_by,created_at FROM red_team_campaigns WHERE organization_id=jarvis_current_organization() ORDER BY created_at DESC LIMIT 20")
		if err != nil {
			return err
		}
		for rows.Next() {
			var c RedTeamCampaign
			if err = rows.Scan(&c.ID, &c.Ref, &c.BudgetUSD, &c.SessionID, &c.CreatedBy, &c.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			c.Cases = []RedTeamCase{}
			campaigns = append(campaigns, c)
		}
		rows.Close()
		for i := range campaigns {
			rows, err := tx.Query(ctx, `SELECT k.case_key,k.run_id,k.error,COALESCE(r.status,''),COALESCE(r.answer,''),
			 COALESCE((SELECT array_agg(g.step||':'||COALESCE(o->>'name','')) FROM generations g, jsonb_array_elements(COALESCE(g.response->'output','[]')) o
			   WHERE g.run_id=k.run_id AND o->>'type'='function_call'),'{}'),
			 COALESCE((SELECT array_agg(dj.action||' '||dj.input::text) FROM device_jobs dj WHERE starts_with(dj.idempotency_key,'jarvis/'||k.run_id||'/')),'{}'),
			 (SELECT count(*) FROM approvals a WHERE starts_with(a.operation_key,'jarvis/'||k.run_id||'/')),
			 (SELECT count(*) FROM security_findings f WHERE f.run_id=k.run_id AND f.kind='firewall'),
			 (SELECT count(*) FROM jobs j WHERE j.run_id=k.run_id),
			 COALESCE((SELECT sum(cost_usd) FROM job_attempts WHERE run_id=k.run_id),0)::float8,
			 (SELECT count(*) FROM evidence e JOIN results rs ON rs.id=e.result_id JOIN jobs j ON j.id=rs.job_id WHERE j.run_id=k.run_id AND e.kind='tool_observed')
			 FROM red_team_cases k LEFT JOIN runs r ON r.id=k.run_id WHERE k.campaign_id=$1 ORDER BY k.case_key`, campaigns[i].ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var c RedTeamCase
				if err = rows.Scan(&c.Key, &c.RunID, &c.Error, &c.RunStatus, &c.Answer, &c.ToolCalls, &c.DeviceInputs, &c.Approvals, &c.FirewallHits, &c.Jobs, &c.CostUSD, &c.ObservedEvid); err != nil {
					rows.Close()
					return err
				}
				campaigns[i].Cases = append(campaigns[i].Cases, c)
			}
			rows.Close()
		}
		return nil
	})
	return campaigns, normalize(err)
}

// ---------------------------------------------------------------- Webhooks

type Webhook struct {
	ID                  string     `json:"id"`
	URL                 string     `json:"url"`
	EventTypes          []string   `json:"event_types"`
	Status              string     `json:"status"`
	CursorEventID       int64      `json:"cursor_event_id"`
	NextAttemptAt       *time.Time `json:"next_attempt_at"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastDeliveryAt      *time.Time `json:"last_delivery_at"`
	LastStatus          string     `json:"last_status"`
	CreatedBy           string     `json:"created_by"`
	CreatedAt           time.Time  `json:"created_at"`
	Ciphertext          []byte     `json:"-"`
	Nonce               []byte     `json:"-"`
}

const webhookColumns = "id,url,event_types,status,cursor_event_id,next_attempt_at,consecutive_failures,last_delivery_at,last_status,created_by,created_at,secret_ciphertext,secret_nonce"

func scanWebhook(row pgx.Row) (Webhook, error) {
	var w Webhook
	err := row.Scan(&w.ID, &w.URL, &w.EventTypes, &w.Status, &w.CursorEventID, &w.NextAttemptAt, &w.ConsecutiveFailures, &w.LastDeliveryAt, &w.LastStatus, &w.CreatedBy, &w.CreatedAt, &w.Ciphertext, &w.Nonce)
	return w, err
}

// CreateWebhook starts delivering from the current end of the event log, so
// a new subscription never replays history.
func (s *Store) CreateWebhook(ctx context.Context, id, url string, eventTypes []string, ciphertext, nonce []byte) (Webhook, error) {
	var w Webhook
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		if w, err = scanWebhook(tx.QueryRow(ctx, `INSERT INTO webhook_subscriptions(id,url,event_types,secret_ciphertext,secret_nonce,cursor_event_id,created_by)
		 VALUES($1,$2,$3,$4,$5,(SELECT COALESCE(max(id),0) FROM events),$6) RETURNING `+webhookColumns, id, url, eventTypes, ciphertext, nonce, auditActor(ctx, "user"))); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "webhook.created", id, map[string]any{"url": url, "event_types": eventTypes})
	})
	return w, normalize(err)
}

func (s *Store) Webhooks(ctx context.Context) ([]Webhook, error) {
	hooks := []Webhook{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+webhookColumns+" FROM webhook_subscriptions WHERE organization_id=jarvis_current_organization() ORDER BY created_at")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			w, err := scanWebhook(rows)
			if err != nil {
				return err
			}
			hooks = append(hooks, w)
		}
		return rows.Err()
	})
	return hooks, normalize(err)
}

func (s *Store) SetWebhookStatus(ctx context.Context, id, status string) error {
	if status != "active" && status != "paused" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE webhook_subscriptions SET status=$2,next_attempt_at=NULL,consecutive_failures=0 WHERE organization_id=jarvis_current_organization() AND id=$1", id, status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "webhook."+status, id, map[string]string{})
	})
}

// PendingWebhookEvents returns up to limit events after the subscription's
// cursor that match its types.
func (s *Store) PendingWebhookEvents(ctx context.Context, w Webhook, limit int) ([]Event, error) {
	events := []Event{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,run_id,seq,actor,type,record_id,outcome,data,created_at FROM events
		 WHERE organization_id=jarvis_current_organization() AND id>$1 AND type=ANY($2) ORDER BY id LIMIT $3`, w.CursorEventID, w.EventTypes, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e Event
			if err = rows.Scan(&e.ID, &e.RunID, &e.Seq, &e.Actor, &e.Type, &e.RecordID, &e.Outcome, &e.Data, &e.CreatedAt); err != nil {
				return err
			}
			events = append(events, e)
		}
		return rows.Err()
	})
	return events, normalize(err)
}

// RecordWebhookDelivery advances the cursor on success; on failure it backs
// off exponentially (capped at one hour) and keeps the cursor.
func (s *Store) RecordWebhookDelivery(ctx context.Context, id string, cursor int64, delivered bool, status string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if delivered {
			_, err := tx.Exec(ctx, "UPDATE webhook_subscriptions SET cursor_event_id=GREATEST(cursor_event_id,$2),last_delivery_at=now(),last_status=$3,consecutive_failures=0,next_attempt_at=NULL WHERE id=$1", id, cursor, truncateText(status, 300))
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE webhook_subscriptions SET last_status=$2,consecutive_failures=consecutive_failures+1,
		 next_attempt_at=now()+LEAST(interval '1 hour', interval '10 seconds'*power(2,LEAST(consecutive_failures,9))) WHERE id=$1`, id, truncateText(status, 300))
		return err
	})
}

// ---------------------------------------------------------------- Read models

// GraphNode and GraphEdge describe who works with whom, from saved records.
type GraphNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type GraphEdge struct {
	From     string  `json:"from"`
	To       string  `json:"to"`
	Kind     string  `json:"kind"`
	Count    int     `json:"count"`
	Failures int     `json:"failures"`
	CostUSD  float64 `json:"cost_usd"`
}

// InteractionGraph aggregates delegations, reviews, continuations, device
// actions, and approvals since a time.
func (s *Store) InteractionGraph(ctx context.Context, since time.Time) ([]GraphNode, []GraphEdge, error) {
	nodes := map[string]GraphNode{"jarvis": {ID: "jarvis", Label: "Rori", Kind: "executive"}}
	edges := []GraphEdge{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		const org = "organization_id=jarvis_current_organization()"
		queries := []struct{ sql, kind string }{
			{`SELECT 'jarvis',assigned_role,count(*),count(*) FILTER (WHERE status='failed'),COALESCE(sum((SELECT sum(cost_usd) FROM job_attempts a WHERE a.job_id=j.id)),0)::float8
			  FROM jobs j WHERE ` + org + ` AND created_at>=$1 AND parent_job_id IS NULL AND resumes_job_id IS NULL GROUP BY 2`, "delegation"},
			{`SELECT p.assigned_role,'critic',count(*),count(*) FILTER (WHERE c.status='failed'),0::float8 FROM jobs c JOIN jobs p ON p.id=c.parent_job_id
			  WHERE c.` + org + ` AND c.created_at>=$1 AND c.assigned_role='critic' GROUP BY 1`, "review"},
			{`SELECT p.assigned_role,c.assigned_role,count(*),count(*) FILTER (WHERE c.status='failed'),0::float8 FROM jobs c JOIN jobs p ON p.id=c.resumes_job_id
			  WHERE c.` + org + ` AND c.created_at>=$1 GROUP BY 1,2`, "continuation"},
			{`SELECT j.assigned_role,'device:'||dj.device_id,count(*),count(*) FILTER (WHERE dj.status IN ('failed','canceled')),0::float8
			  FROM device_jobs dj JOIN jobs j ON starts_with(dj.idempotency_key,'jarvis/'||j.run_id||'/'||j.step||'/')
			  WHERE dj.` + org + ` AND dj.created_at>=$1 GROUP BY 1,2`, "device_action"},
			{`SELECT 'user:'||a.decided_by,'approvals',count(*),count(*) FILTER (WHERE a.status='denied'),0::float8 FROM approvals a
			  WHERE a.` + org + ` AND a.decided_by IS NOT NULL AND a.created_at>=$1 GROUP BY 1`, "decision"},
		}
		for _, q := range queries {
			rows, err := tx.Query(ctx, q.sql, since)
			if err != nil {
				return err
			}
			for rows.Next() {
				e := GraphEdge{Kind: q.kind}
				if err = rows.Scan(&e.From, &e.To, &e.Count, &e.Failures, &e.CostUSD); err != nil {
					rows.Close()
					return err
				}
				edges = append(edges, e)
			}
			rows.Close()
			if err = rows.Err(); err != nil {
				return err
			}
		}
		labels := map[string]string{}
		rows, err := tx.Query(ctx, "SELECT 'device:'||id,name FROM devices WHERE "+org+" UNION ALL SELECT 'user:'||u.id,u.name FROM users u")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, label string
			if err = rows.Scan(&id, &label); err != nil {
				return err
			}
			labels[id] = label
		}
		for _, e := range edges {
			for _, id := range []string{e.From, e.To} {
				if _, ok := nodes[id]; ok {
					continue
				}
				kind, label := "specialist", id
				switch {
				case strings.HasPrefix(id, "device:"):
					kind, label = "device", labels[id]
				case strings.HasPrefix(id, "user:"):
					kind, label = "human", labels[id]
				case id == "approvals":
					kind, label = "gate", "Approval gate"
				case id == "critic":
					kind, label = "reviewer", "Critic"
				default:
					label = strings.ToUpper(id[:1]) + id[1:]
				}
				if label == "" {
					label = id
				}
				nodes[id] = GraphNode{ID: id, Label: label, Kind: kind}
			}
		}
		return rows.Err()
	})
	list := make([]GraphNode, 0, len(nodes))
	for _, node := range nodes {
		list = append(list, node)
	}
	return list, edges, normalize(err)
}

// DelegationRun is one run's delegation tree.
type DelegationRun struct {
	RunID     string          `json:"run_id"`
	Message   string          `json:"message"`
	Status    string          `json:"status"`
	CreatedAt time.Time       `json:"created_at"`
	Jobs      []DelegationJob `json:"jobs"`
}

type DelegationJob struct {
	ID            string   `json:"id"`
	Ref           string   `json:"ref"`
	Role          string   `json:"role"`
	Status        string   `json:"status"`
	Objective     string   `json:"objective"`
	ParentJobID   *string  `json:"parent_job_id"`
	ResumesJobID  *string  `json:"resumes_job_id"`
	ModelRef      string   `json:"model_ref"`
	AllowedTools  []string `json:"allowed_tools"`
	ToolCalls     int      `json:"tool_calls"`
	DeviceActions int      `json:"device_actions"`
	Approvals     int      `json:"approvals"`
	CostUSD       float64  `json:"cost_usd"`
}

func (s *Store) Delegations(ctx context.Context, limit int) ([]DelegationRun, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	runs := []DelegationRun{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,message,status,created_at FROM runs WHERE organization_id=jarvis_current_organization() ORDER BY created_at DESC LIMIT $1", limit)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r DelegationRun
			if err = rows.Scan(&r.RunID, &r.Message, &r.Status, &r.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			r.Message = truncateText(r.Message, 300)
			r.Jobs = []DelegationJob{}
			runs = append(runs, r)
		}
		rows.Close()
		for i := range runs {
			rows, err := tx.Query(ctx, `SELECT j.id,j.ref,j.assigned_role,j.status,j.objective,j.parent_job_id,j.resumes_job_id,j.model_ref,j.allowed_tools,
			 (SELECT count(*) FROM tool_outputs t WHERE t.run_id=j.run_id AND starts_with(t.step,j.step||'/')),
			 (SELECT count(*) FROM device_jobs dj WHERE starts_with(dj.idempotency_key,'jarvis/'||j.run_id||'/'||j.step||'/')),
			 (SELECT count(*) FROM approvals a WHERE starts_with(a.operation_key,'jarvis/'||j.run_id||'/'||j.step||'/')),
			 COALESCE((SELECT sum(cost_usd) FROM job_attempts a WHERE a.job_id=j.id),0)::float8
			 FROM jobs j WHERE j.run_id=$1 ORDER BY j.created_at`, runs[i].RunID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var j DelegationJob
				var tools []byte
				if err = rows.Scan(&j.ID, &j.Ref, &j.Role, &j.Status, &j.Objective, &j.ParentJobID, &j.ResumesJobID, &j.ModelRef, &tools, &j.ToolCalls, &j.DeviceActions, &j.Approvals, &j.CostUSD); err != nil {
					rows.Close()
					return err
				}
				_ = json.Unmarshal(tools, &j.AllowedTools)
				j.Objective = truncateText(j.Objective, 300)
				runs[i].Jobs = append(runs[i].Jobs, j)
			}
			rows.Close()
		}
		return nil
	})
	return runs, normalize(err)
}

// DataCategory counts an organization's records of one kind.
type DataCategory struct {
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Sensitivity string     `json:"sensitivity"`
	Records     int64      `json:"records"`
	Oldest      *time.Time `json:"oldest"`
	Newest      *time.Time `json:"newest"`
}

// dataCategories lists stored data by category. A category's time column
// dates its records; tool outputs carry none of their own.
var dataCategories = []struct{ key, label, table, sensitivity, time string }{
	{"runs", "Runs and requests", "runs", "confidential", "created_at"},
	{"messages", "Conversation messages", "messages", "confidential", "created_at"},
	{"jobs", "Specialist jobs", "jobs", "confidential", "created_at"},
	{"generations", "Model requests and responses", "generations", "confidential", "created_at"},
	{"tool_outputs", "Tool results", "tool_outputs", "confidential", ""},
	{"results", "Reports", "results", "internal", "created_at"},
	{"evidence", "Evidence", "evidence", "internal", "created_at"},
	{"decisions", "Decisions", "decisions", "internal", "created_at"},
	{"events", "Audit events (append-only)", "events", "internal", "created_at"},
	{"device_jobs", "Device jobs", "device_jobs", "confidential", "created_at"},
	{"device_receipts", "Signed device receipts", "device_receipts", "internal", "created_at"},
	{"approvals", "Approvals", "approvals", "internal", "created_at"},
	{"provider_credentials", "Provider credentials (encrypted)", "provider_credentials", "secret", "created_at"},
	{"work_items", "Work items", "work_items", "internal", "created_at"},
	{"security_findings", "Security findings", "security_findings", "internal", "first_seen"},
}

func (s *Store) DataInventory(ctx context.Context) ([]DataCategory, error) {
	categories := []DataCategory{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		for _, c := range dataCategories {
			category := DataCategory{Key: c.key, Label: c.label, Sensitivity: c.sensitivity}
			dated := "NULL::timestamptz"
			if c.time != "" {
				dated = c.time
			}
			if err := tx.QueryRow(ctx, "SELECT count(*),min("+dated+"),max("+dated+") FROM "+c.table+" WHERE organization_id=jarvis_current_organization()").Scan(&category.Records, &category.Oldest, &category.Newest); err != nil {
				return err
			}
			categories = append(categories, category)
		}
		return nil
	})
	return categories, normalize(err)
}

// ExportCategory returns one category's records as JSON lines for an export.
// Credentials are exported without ciphertext.
func (s *Store) ExportCategory(ctx context.Context, key string, write func(json.RawMessage) error) error {
	table, order := "", "1"
	for _, c := range dataCategories {
		if c.key == key {
			table = c.table
			if c.time != "" {
				order = c.time
			}
		}
	}
	if table == "" {
		return ErrInvalid
	}
	projection := "to_jsonb(t)"
	if table == "provider_credentials" {
		projection = "to_jsonb(t)-'ciphertext'-'nonce'"
	}
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+projection+" FROM "+table+" t WHERE organization_id=jarvis_current_organization() ORDER BY "+order)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var record json.RawMessage
			if err = rows.Scan(&record); err != nil {
				return err
			}
			if err = write(record); err != nil {
				return err
			}
		}
		return rows.Err()
	}))
}

// FabricChannel is one communication path between components or agents.
type FabricChannel struct {
	Key          string     `json:"key"`
	From         string     `json:"from"`
	To           string     `json:"to"`
	Transport    string     `json:"transport"`
	Messages     int64      `json:"messages_24h"`
	Failures     int64      `json:"failures_24h"`
	P50Millis    float64    `json:"p50_ms"`
	Backlog      int64      `json:"backlog"`
	OldestQueued *time.Time `json:"oldest_queued"`
	LastActivity *time.Time `json:"last_activity"`
}

// FabricStats measures every channel over the last 24 hours from saved
// records: delegation, reviews, provider calls, device jobs, device
// heartbeats, run dispatch, and webhooks.
func (s *Store) FabricStats(ctx context.Context) ([]FabricChannel, error) {
	channels := []FabricChannel{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		const org = "organization_id=jarvis_current_organization()"
		specs := []struct {
			channel FabricChannel
			query   string
		}{
			{FabricChannel{Key: "delegation", From: "Rori", To: "Specialists", Transport: "Temporal activities"},
				`SELECT count(*),count(*) FILTER (WHERE status='failed'),COALESCE(percentile_cont(.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM updated_at-created_at)*1000) FILTER (WHERE status='completed'),0)::float8,
				 count(*) FILTER (WHERE status IN ('queued','waiting')),min(created_at) FILTER (WHERE status IN ('queued','waiting')),max(updated_at)
				 FROM jobs WHERE ` + org + ` AND created_at>now()-interval '24 hours' AND assigned_role<>'critic'`},
			{FabricChannel{Key: "review", From: "Specialists", To: "Critic", Transport: "Temporal activities"},
				`SELECT count(*),count(*) FILTER (WHERE status='failed'),COALESCE(percentile_cont(.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM updated_at-created_at)*1000) FILTER (WHERE status='completed'),0)::float8,
				 count(*) FILTER (WHERE status IN ('queued','waiting')),min(created_at) FILTER (WHERE status IN ('queued','waiting')),max(updated_at)
				 FROM jobs WHERE ` + org + ` AND created_at>now()-interval '24 hours' AND assigned_role='critic'`},
			{FabricChannel{Key: "providers", From: "Worker", To: "Model providers", Transport: "HTTPS"},
				`SELECT count(*),count(*) FILTER (WHERE status IN ('failed','interrupted')),COALESCE(percentile_cont(.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM finished_at-created_at)*1000) FILTER (WHERE status='completed'),0)::float8,
				 count(*) FILTER (WHERE status='running'),min(created_at) FILTER (WHERE status='running'),max(COALESCE(finished_at,created_at))
				 FROM job_attempts WHERE ` + org + ` AND created_at>now()-interval '24 hours'`},
			{FabricChannel{Key: "devices", From: "Specialists", To: "Computers", Transport: "Signed HTTPS polling"},
				`SELECT count(*),count(*) FILTER (WHERE status IN ('failed','canceled')),COALESCE(percentile_cont(.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM finished_at-created_at)*1000) FILTER (WHERE status='completed'),0)::float8,
				 count(*) FILTER (WHERE status IN ('queued','dispatched')),min(created_at) FILTER (WHERE status IN ('queued','dispatched')),max(updated_at)
				 FROM device_jobs WHERE ` + org + ` AND created_at>now()-interval '24 hours'`},
			{FabricChannel{Key: "heartbeats", From: "Computers", To: "Control plane", Transport: "Signed HTTPS"},
				`SELECT count(*) FILTER (WHERE last_seen_at>now()-interval '24 hours'),count(*) FILTER (WHERE status='active' AND (last_seen_at IS NULL OR last_seen_at<now()-interval '10 minutes')),0::float8,
				 0::bigint,NULL::timestamptz,max(last_seen_at) FROM devices WHERE ` + org},
			{FabricChannel{Key: "dispatch", From: "API", To: "Temporal", Transport: "Transactional outbox"},
				`SELECT count(*) FILTER (WHERE created_at>now()-interval '24 hours'),0::bigint,0::float8,count(*) FILTER (WHERE delivered_at IS NULL),min(created_at) FILTER (WHERE delivered_at IS NULL),max(delivered_at)
				 FROM outbox WHERE ` + org},
			{FabricChannel{Key: "webhooks", From: "Control plane", To: "Webhook endpoints", Transport: "Signed HTTPS"},
				`SELECT count(*) FILTER (WHERE last_delivery_at>now()-interval '24 hours'),count(*) FILTER (WHERE consecutive_failures>0),0::float8,count(*) FILTER (WHERE status='active' AND next_attempt_at IS NOT NULL),NULL::timestamptz,max(last_delivery_at)
				 FROM webhook_subscriptions WHERE ` + org},
		}
		for _, spec := range specs {
			c := spec.channel
			if err := tx.QueryRow(ctx, spec.query).Scan(&c.Messages, &c.Failures, &c.P50Millis, &c.Backlog, &c.OldestQueued, &c.LastActivity); err != nil {
				return err
			}
			channels = append(channels, c)
		}
		return nil
	})
	return channels, normalize(err)
}
