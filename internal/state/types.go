package state

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"paro/internal/model"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
	ErrCanceled = errors.New("run canceled")
)

type Conflict struct {
	ActiveRunID string `json:"active_run_id,omitempty"`
	Message     string `json:"error"`
}

func (e *Conflict) Error() string { return e.Message }
func (e *Conflict) Unwrap() error { return ErrConflict }

func ID() string { var b [16]byte; _, _ = rand.Read(b[:]); return hex.EncodeToString(b[:]) }

type Config struct {
	Model           string              `json:"model"`
	RoleModels      map[string]string   `json:"role_models,omitempty"`
	RoleTools       map[string][]string `json:"role_tools,omitempty"`
	Complexity      string              `json:"complexity,omitempty"`
	ComplexityScore int                 `json:"complexity_score,omitempty"`
	ReasoningEffort string              `json:"reasoning_effort,omitempty"`
	PromptVersion   string              `json:"prompt_version"`
	Executive       string              `json:"executive"`
	Specialists     map[string]string   `json:"specialists"`
	Tools           []model.Tool        `json:"tools"`
	ReportFormat    *model.Format       `json:"report_format"`
	ManagerRounds   int                 `json:"manager_rounds"`
	MaxJobs         int                 `json:"max_jobs"`
	MaxTools        int                 `json:"max_tools"`
	MaxAttempts     int                 `json:"max_attempts"`
	// SpecialistTools freezes each role's function-tool contract. A role
	// without tools returns its report through ReportFormat in one turn.
	SpecialistTools map[string][]model.Tool `json:"specialist_tools,omitempty"`
	SpecialistTurns int                     `json:"specialist_turns,omitempty"`
	// FallbackModels lists, per role (including "jarvis"), the frozen routes
	// tried in order when the primary route has exhausted its quota.
	FallbackModels map[string][]string `json:"fallback_models,omitempty"`
	// RoleFormats overrides ReportFormat for a role without function tools.
	RoleFormats map[string]*model.Format `json:"role_formats,omitempty"`
	// Routing records how the model steward's policy chose this run's routes.
	Routing            *RoutingDecision         `json:"routing,omitempty"`
	InvestmentStrategy *StrategyResearchRequest `json:"investment_strategy,omitempty"`
	WorkingRules       *WorkingRules            `json:"working_rules,omitempty"`
	ProjectContext     *AlienProjectContext     `json:"project_context,omitempty"`
}

// RoutingDecision is the frozen record of policy-based route selection.
type RoutingDecision struct {
	PolicyVersion     int64               `json:"policy_version"`
	APINexRuleVersion int                 `json:"apinex_rule_version,omitempty"`
	APINexRoutes      map[string][]string `json:"apinex_routes,omitempty"`
	Tier              string              `json:"tier"`
	Explored          map[string]string   `json:"explored,omitempty"`
}

type Submit struct {
	BatchID     string `json:"-"` // Only the internal scheduler can attach a queue admission.
	WorkID      string `json:"work_id,omitempty"`
	SessionID   string `json:"session_id"`
	Message     string `json:"message"`
	ProjectID   string `json:"project_id"`
	ObjectiveID string `json:"objective_id"`
	Model       string `json:"model,omitempty"`
	Key         string `json:"-"`
}

type Run struct {
	ID           string            `json:"id"`
	SessionID    string            `json:"session_id"`
	ProjectID    *string           `json:"project_id"`
	ObjectiveID  *string           `json:"objective_id"`
	Status       string            `json:"status"`
	Message      string            `json:"message"`
	Answer       string            `json:"answer"`
	Error        string            `json:"error"`
	Config       Config            `json:"config"`
	InitialInput []json.RawMessage `json:"initial_input"`
	WorkflowID   string            `json:"workflow_id"`
	CreatedAt    time.Time         `json:"created_at"`
}

type Generation struct {
	RunID    string          `json:"run_id"`
	Step     string          `json:"step"`
	JobID    *string         `json:"job_id"`
	Role     string          `json:"role"`
	Request  model.Request   `json:"request"`
	Response *model.Response `json:"response"`
	Status   string          `json:"status"`
	Attempts int             `json:"attempts"`
	Error    string          `json:"error"`
	// FallbackIndex selects the route in the run's model chain.
	FallbackIndex int        `json:"fallback_index"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
}

type Assignment struct {
	Objective       string   `json:"objective"`
	Context         string   `json:"context"`
	SuccessCriteria []string `json:"success_criteria"`
	ProjectID       string   `json:"project_id"`
}

type DecisionInput struct {
	Title          string   `json:"title"`
	Recommendation string   `json:"recommendation"`
	Rationale      string   `json:"rationale"`
	ProjectID      string   `json:"project_id"`
	EvidenceIDs    []string `json:"evidence_ids"`
	ResultIDs      []string `json:"result_ids"`
	SupersedesID   string   `json:"supersedes_id"`
}

type Filter struct {
	AgentID   string
	ProjectID string
	SessionID string
	RunID     string
	DeviceID  string
	Status    string
	Query     string
	Limit     int
	Offset    int
}

type Event struct {
	ID        int64           `json:"id"`
	RunID     *string         `json:"run_id"`
	Seq       *int64          `json:"seq"`
	Actor     string          `json:"actor"`
	Type      string          `json:"type"`
	RecordID  string          `json:"record_id"`
	Outcome   string          `json:"outcome"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}

type RegisterDeviceInput struct {
	Name         string   `json:"name"`
	Hostname     string   `json:"hostname"`
	Platform     string   `json:"platform"`
	Version      string   `json:"version"`
	Capabilities []string `json:"capabilities"`
	PublicKey    string   `json:"public_key"`
}

type DeviceJobInput struct {
	DeviceID       string          `json:"device_id"`
	ProjectID      string          `json:"project_id,omitempty"`
	ObjectiveID    string          `json:"objective_id,omitempty"`
	Action         string          `json:"action"`
	Input          json.RawMessage `json:"input"`
	TimeoutSeconds int             `json:"timeout_seconds,omitempty"`
	Key            string          `json:"-"`
}

type DeviceJob struct {
	ID                 string          `json:"id"`
	DeviceID           string          `json:"device_id"`
	ProjectID          *string         `json:"project_id"`
	ObjectiveID        *string         `json:"objective_id"`
	Action             string          `json:"action"`
	RequiredCapability string          `json:"required_capability"`
	Input              json.RawMessage `json:"input"`
	Output             json.RawMessage `json:"output"`
	Status             string          `json:"status"`
	Error              string          `json:"error"`
	TimeoutSeconds     int             `json:"timeout_seconds"`
	WorkflowID         string          `json:"workflow_id"`
	StartedAt          *time.Time      `json:"started_at"`
	FinishedAt         *time.Time      `json:"finished_at"`
	CreatedAt          time.Time       `json:"created_at"`
}

type Approval struct {
	ID            string          `json:"id"`
	Ref           string          `json:"ref"`
	RequestedBy   string          `json:"requested_by"`
	Action        string          `json:"action"`
	ResourceType  string          `json:"resource_type"`
	ResourceID    string          `json:"resource_id"`
	Proposal      json.RawMessage `json:"proposal"`
	ProposalHash  string          `json:"proposal_hash"`
	Policy        string          `json:"policy"`
	RiskScore     int             `json:"risk_score"`
	BlastRadius   string          `json:"blast_radius"`
	Justification string          `json:"justification"`
	Status        string          `json:"status"`
	DecidedBy     *string         `json:"decided_by"`
	DecidedAt     *time.Time      `json:"decided_at"`
	DeviceJobID   *string         `json:"device_job_id"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}
