export type ProtectedAsset = {
  id: string; ref: string; name: string; kind: string; url: string; version: string; exposure: "private" | "invited" | "public";
  owner: string; telemetry: string[]; notes: string; status: "active" | "retired"; created_by: string; created_at: string; updated_at: string;
};
export type AssetInput = Partial<Pick<ProtectedAsset, "name" | "kind" | "url" | "version" | "exposure" | "owner" | "telemetry" | "notes" | "status">>;
export type Technique = { id: string; name: string; tactic: string; rules: string[]; covered: boolean; note?: string };
export type Honeytoken = {
  id: string; ref: string; label: string; placement: string; created_by: string; created_at: string;
  revoked_at: string | null; last_tripped_at: string | null; trips: number; token?: string;
};
export type ThreatHypothesis = {
  id: string; ref: string; title: string; horizon_days: 7 | 30 | 90; status: "proposed" | "under_review" | "supported" | "contradicted" | "expired" | "unresolved";
  assets: string[]; fields: Record<string, string>; owner: string; review_at: string; expires_at: string; revision: number; created_by: string; created_at: string; updated_at: string;
};
export type HypothesisInput = Partial<Pick<ThreatHypothesis, "title" | "horizon_days" | "status" | "assets" | "fields" | "owner">> & { expected_revision?: number; evidence_ids?: string[] };
export type AuthFailure = { id: number; method: string; token_hint: string; remote_ip: string; user_agent: string; path: string; reason: string; created_at: string };
export type AlienGuest = { id: string; ref: string; name: string; runtime: string; status: string; project_ids: string[] };
export type InvestigationTask = { id: string; ref: string; agent_id: string; project_id: string; title: string; status: string; created_at: string; updated_at: string };
export type Investigations = { tasks: InvestigationTask[]; agents: AlienGuest[] };
export type CyberGuardOverview = {
  assets: ProtectedAsset[]; techniques: Technique[]; hypotheses: ThreatHypothesis[]; honeytokens: Honeytoken[];
  findings: Record<string, Record<string, number>>; auth_failures_24h: number; unattributed_24h?: number;
  firewall_mode: string; egress_enforced: boolean; last_scan: string | null; telemetry_kinds: string[]; hypothesis_fields: string[];
};

export type CyberCollector = { id:string; ref:string; project_id:string; asset_id:string; name:string; vendor:"native"|"application"|"crowdsec"|"wazuh"|"suricata"|"gateway"|"verifier"; heartbeat_seconds:number; status:"active"|"revoked"; last_seen:string|null; last_event_at:string|null; last_sequence:number; last_error:string; token?:string };
export type CyberObservation = {id:string;ref:string;project_id:string;asset_id:string;collector_id:string;source_id:string;kind:string;severity:string;summary:string;attributes:Record<string,string>;synthetic:boolean;hash:string;occurred_at:string;received_at:string};
export type CyberCase = {id:string;ref:string;project_id:string;title:string;asset_ids:string[];observation_ids:string[];summary:string;status:"open"|"investigating"|"awaiting_review"|"closed";evidence_id:string;operation_key:string;created_at:string;updated_at:string};
export type CyberEvidence = {id:string;ref:string;project_id:string;case_id?:string;digest:string;content:unknown;created_at:string};
export type CyberPattern = {id:string;ref:string;project_id:string;name:string;event_kind:string;threshold:number;window_seconds:number;severity:string;technique:string;rationale:string;revision:number;status:"proposed"|"active"|"retired"};
export type CyberResponse = {id:string;ref:string;project_id:string;case_id:string;asset_id:string;evidence_id:string;action:"block_ip"|"rate_limit";address:string;duration_seconds:number;limit_per_minute:number;proposal_hash:string;approval_id:string;status:string;synthetic:boolean;active_until:string|null;expires_at:string;last_error:string};
export type CyberReceipt = {id:string;ref:string;proposal_id:string;operation:string;previous_hash:string;hash:string;public_key:string;signature:string;evidence:unknown;created_at:string};
export type CyberIntegration = {id:string;ref:string;project_id:string;asset_id:string;collector_id:string;vendor:string;name:string;status:"not_connected"|"verified"|"stale"|"disabled";last_test_at:string|null;last_error:string};

const base = "/api/control-plane/platform/cyberguard";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${base}/${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (response.status === 204) return undefined as T;
  const body = await response.json().catch(() => ({})) as { error?: string };
  if (!response.ok) throw new Error(body.error ?? `Request failed (${response.status})`);
  return body as T;
}
const send = <T,>(method: string, path: string, body?: unknown) => request<T>(path, { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });

export const cyberguard = {
  collectors: (projectID:string) => request<CyberCollector[]>(`collectors?project_id=${encodeURIComponent(projectID)}`),
  observations: (projectID:string,before="") => request<CyberObservation[]>(`observations?project_id=${encodeURIComponent(projectID)}&before=${encodeURIComponent(before)}`),
  cases: (projectID:string) => request<CyberCase[]>(`cases?project_id=${encodeURIComponent(projectID)}`),
  evidence: (id:string) => request<CyberEvidence>(`evidence/${encodeURIComponent(id)}`),
  patterns: (projectID:string) => request<CyberPattern[]>(`patterns?project_id=${encodeURIComponent(projectID)}`),
  responses: (projectID:string) => request<CyberResponse[]>(`responses?project_id=${encodeURIComponent(projectID)}`),
  receipts: (proposalID:string) => request<CyberReceipt[]>(`receipts?proposal_id=${encodeURIComponent(proposalID)}`),
  integrations: (projectID:string) => request<CyberIntegration[]>(`integrations?project_id=${encodeURIComponent(projectID)}`),
  overview: () => request<CyberGuardOverview>("overview"),
  authFailures: (hours = 24) => request<AuthFailure[]>(`auth-failures?hours=${hours}`),
  createAsset: (input: AssetInput) => send<ProtectedAsset>("POST", "assets", input),
  updateAsset: (id: string, input: AssetInput) => send<ProtectedAsset>("PATCH", `assets/${encodeURIComponent(id)}`, input),
  removeAsset: (id: string) => send<{ removed: boolean }>("DELETE", `assets/${encodeURIComponent(id)}`),
  plantHoneytoken: (label: string, placement: string) => send<Honeytoken>("POST", "honeytokens", { label, placement }),
  revokeHoneytoken: (id: string) => send<{ revoked: boolean }>("DELETE", `honeytokens/${encodeURIComponent(id)}`),
  createHypothesis: (input: HypothesisInput) => send<ThreatHypothesis>("POST", "hypotheses", input),
  updateHypothesis: (id: string, input: HypothesisInput) => send<ThreatHypothesis>("PATCH", `hypotheses/${encodeURIComponent(id)}`, input),
  investigations: (projectID: string) => request<Investigations>(`investigations?project_id=${encodeURIComponent(projectID)}`),
  assignInvestigation: (projectID: string, agentID: string, note: string) => send<InvestigationTask>("POST", "investigations", { project_id: projectID, agent_id: agentID, note }),
};
