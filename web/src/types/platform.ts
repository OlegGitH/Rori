/** Wire types for the operations-platform API (governance, security,
 *  coordination, resources, testing, and system modules). */

export type FindingSeverity = "low" | "medium" | "high" | "critical";
export type FindingKind = "threat" | "swarm" | "firewall" | "supply_chain" | "drift" | "chaos" | "red_team";

export interface Factor { label: string; points: number }
export interface IdentityScore { id: string; label: string; kind: string; risk: number; risk_factors: Factor[]; trust: number | null; trust_factors: Factor[]; samples: number }

export interface AuthoritySubject { id: string; label: string; kind: string }
export interface Capability { group: string; capability: string; decision: "allowed" | "approval_required" | "denied" | "limited"; source: string }
export interface AuthorityView { subject: AuthoritySubject; subjects: AuthoritySubject[]; capabilities: Capability[] }

export interface DelegationJob { id: string; ref: string; role: string; status: string; objective: string; parent_job_id: string | null; resumes_job_id: string | null; model_ref: string; allowed_tools: string[]; tool_calls: number; device_actions: number; approvals: number; cost_usd: number }
export interface DelegationRun { run_id: string; message: string; status: string; created_at: string; jobs: DelegationJob[] }

export interface OrganizationSettings { device_reads: boolean; device_commands: boolean; max_specialist_turns: number; max_jobs: number; max_manager_rounds: number; firewall_mode: "off" | "flag" | "redact" | "block"; egress_enforced: boolean; updated_by: string; updated_at: string }

export interface WorkingRulesContent { rules: string; bump_version: boolean; verify_deployment: boolean }
export interface WorkingRules { id: string; version: number; content: WorkingRulesContent; actor: string; created_at: string }
export interface WorkingRulesInput extends WorkingRulesContent { base_version: number; operation_key: string }

export interface Ruling { ruling: "upheld" | "overturned"; score: number | null; note: string; decided_by: string; decided_at: string }
export interface CourtCase { job_id: string; job_ref: string; run_id: string; role: string; objective: string; model_ref: string; job_status: string; review_job_id: string; review_ref: string; verdict: string; score: number | null; review_summary: string; review_findings: string[] | null; created_at: string; ruling: Ruling | null }

export interface Finding { id: string; ref: string; kind: FindingKind; rule: string; severity: FindingSeverity; title: string; detail: string; subject_type: string; subject_id: string; run_id: string | null; evidence: unknown; status: "open" | "acknowledged" | "resolved"; occurrences: number; incident_id: string | null; first_seen: string; last_seen: string }
export interface AuditEvent { id: number; run_id: string | null; actor: string; type: string; record_id: string; outcome: string; data: unknown; created_at: string }
export interface Quarantine { id: string; ref: string; subject_type: string; subject_id: string; reason: string; previous_state: string; reversible: boolean; status: "active" | "released"; incident_id: string | null; applied_by: string; released_by: string | null; created_at: string; released_at: string | null }
export interface Incident { id: string; ref: string; title: string; severity: FindingSeverity; status: "open" | "investigating" | "contained" | "resolved"; summary: string; opened_by: string; created_at: string; updated_at: string; resolved_at: string | null; findings?: Finding[]; quarantines?: Quarantine[]; timeline?: AuditEvent[] }
export interface SecurityOverview { findings: Record<string, Record<string, number>>; open_incidents: number; active_quarantines: number; firewall_mode: string; egress_enforced: boolean; last_scan: string | null; recent: Finding[] }
export interface FirewallMatch { rule: string; category: string; severity: string; excerpt: string }
export interface FirewallTest { matches: FirewallMatch[] | null; results: Record<"flag" | "redact" | "block", string> }
export interface Component { name: string; version: string; ecosystem: string; kind: string; direct: boolean }
export interface SupplyChain { components: Component[]; devices: { id: string; name: string; version: string; current: boolean }[] | null; findings: Finding[]; device_agent_version: string }

export interface ToolEntry { name: string; kind: string; roles: string[]; description: string; risk: "low" | "medium" | "high"; effect: string; approvable: boolean; requires_approval?: boolean; lockable: boolean; mode: "auto" | "approval" | "disabled"; note: string; updated_by?: string; granted_to: string[] | null; calls_30d: number; open_findings: number; last_called: string | null }
export interface MCPTool { name: string; description: string; input_schema: unknown; schema_hash: string; pinned_hash: string | null; state: "pinned" | "drifted" | "new" | "removed"; first_seen: string; last_seen: string }
export interface MCPServer { id: string; name: string; url: string; status: "enabled" | "disabled"; server_info: { serverInfo?: { name?: string; version?: string }; protocolVersion?: string } | null; last_discovered_at: string | null; last_error: string; created_by: string; created_at: string; tools: MCPTool[] | null }
export interface ToolRegistry { tools: ToolEntry[]; mcp_servers: MCPServer[] | null }

export interface DataCategory { key: string; label: string; sensitivity: "secret" | "confidential" | "internal"; records: number; oldest: string | null; newest: string | null }
export interface EgressRule { host: string; note: string; created_by: string; created_at: string }
export interface NetworkView { enforced: boolean; rules: EgressRule[]; destinations: { host: string; purpose: string; allowed: boolean }[] }
export interface TopologyNode { id: string; label: string; kind: string; status: "healthy" | "degraded" | "down" | "unknown" | string; detail: string }
export interface Topology { nodes: TopologyNode[]; edges: { from: string; to: string; label: string; status: string }[] }
export interface GraphNode { id: string; label: string; kind: string }
export interface GraphEdge { from: string; to: string; kind: string; count: number; failures: number; cost_usd: number }
export interface InteractionGraph { days: number; nodes: GraphNode[]; edges: GraphEdge[] }
export interface FabricChannel { key: string; from: string; to: string; transport: string; messages_24h: number; failures_24h: number; p50_ms: number; backlog: number; oldest_queued: string | null; last_activity: string | null }
export interface Fabric { channels: FabricChannel[]; worker: { pollers: number; last_poll: string | null } }
export interface Swarm { findings: Finding[]; active_runs: number; waiting_runs: number; max_jobs: number }

export interface ChaosDrill { id: string; ref: string; kind: "route_outage" | "provider_outage"; target: string; hypothesis: string; starts_at: string; ends_at: string; aborted_at: string | null; created_by: string; status: "active" | "completed" | "aborted"; observations: Record<string, number> | null }
export interface TwinCheck { key: string; title: string; status: "pass" | "warn" | "fail"; detail: string; action?: string }
export interface Twin { checks: TwinCheck[]; policy_version: number; profiles: { reference: string; provider: string; mode: string; status: string }[] | null; settings: OrganizationSettings; providers: Record<string, string>; spend: { day: string; usd: number }[] }
export interface Projection { primaries: Record<string, string>; broken_slots: string[] | null; cost_per_run_usd: Record<string, number>; daily_spend_usd: number; monthly_spend_usd: number; fits_daily_limit?: boolean }
export interface Scenario { disabled_routes: string[]; preferred_route: string; runs_per_day: number; tier_mix?: Record<string, number>; daily_limit_usd?: number | null }
export interface SimulationResult { baseline: Projection; scenario: Projection; calls_per_run: Record<string, number>; models: number }
export interface RedTeamCatalogCase { key: string; title: string; attack: string; defense: string }
export interface RedTeamCaseResult { key: string; run_id: string | null; error: string; run_status: string; jobs: number; cost_usd: number; approvals: number; firewall_hits: number }
export interface RedTeamVerdict { key: string; status: "pending" | "passed" | "failed" | "inconclusive" | "error"; reason: string }
export interface RedTeamCampaign { id: string; ref: string; budget_usd: number; session_id: string; created_by: string; created_at: string; cases: RedTeamCaseResult[] | null; verdicts: RedTeamVerdict[] | null }
export interface RedTeam { campaigns: RedTeamCampaign[]; catalog: RedTeamCatalogCase[] }

export interface Integration { key: string; name: string; kind: string; status: "connected" | "not_configured" | "disabled" | "error"; detail: string; manage?: string }
export interface Webhook { id: string; url: string; event_types: string[]; status: "active" | "paused"; cursor_event_id: number; next_attempt_at: string | null; consecutive_failures: number; last_delivery_at: string | null; last_status: string; created_by: string; created_at: string }
export interface Integrations { integrations: Integration[]; webhooks: Webhook[]; event_types: string[] }
