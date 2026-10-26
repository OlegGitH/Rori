import type { AuthorityView, ChaosDrill, CourtCase, DataCategory, DelegationRun, Fabric, Finding, FirewallTest, Incident, IdentityScore, InteractionGraph, Integrations, MCPServer, NetworkView, OrganizationSettings, Quarantine, RedTeam, Scenario, SecurityOverview, SimulationResult, SupplyChain, Swarm, ToolRegistry, Topology, Twin, Webhook } from "@/types/platform";
import type { WorkingRules, WorkingRulesInput } from "@/types/platform";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane/platform/${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(typeof body.error === "string" && body.error ? body.error : `Request failed (${response.status})`);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}
const send = <T>(method: string, path: string, body?: unknown) => request<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) });
const segment = encodeURIComponent;

export const platform = {
  authority: (subject?: string) => request<AuthorityView>(`authority${subject ? `?subject=${segment(subject)}` : ""}`),
  delegations: () => request<DelegationRun[]>("delegations?limit=20"),
  settings: () => request<OrganizationSettings>("settings"),
  updateSettings: (settings: OrganizationSettings) => send<OrganizationSettings>("PUT", "settings", settings),
  workingRules: () => request<WorkingRules>("settings/working-rules"),
  saveWorkingRules: (input: WorkingRulesInput) => send<WorkingRules>("PUT", "settings/working-rules", input),
  court: () => request<CourtCase[]>("court?limit=50"),
  rule: (job: string, ruling: "upheld" | "overturned", score: number | null, note: string) => send("POST", `court/${segment(job)}/ruling`, { ruling, score, note }),
  trust: () => request<IdentityScore[]>("trust"),

  securityOverview: () => request<SecurityOverview>("security/overview"),
  findings: (kind?: string, status?: string) => request<Finding[]>(`findings?${new URLSearchParams({ ...(kind ? { kind } : {}), ...(status ? { status } : {}) })}`),
  setFindingStatus: (id: string, status: Finding["status"]) => send<Finding>("PATCH", `findings/${segment(id)}`, { status }),
  scan: () => send<{ new_findings: number }>("POST", "sentinel/scan"),
  incidents: () => request<Incident[]>("incidents"),
  incident: (id: string) => request<Incident>(`incidents/${segment(id)}`),
  openIncident: (title: string, severity: string, summary: string, findingIDs: string[]) => send<Incident>("POST", "incidents", { title, severity, summary, finding_ids: findingIDs }),
  updateIncident: (id: string, status: Incident["status"], summary: string) => send<Incident>("PATCH", `incidents/${segment(id)}`, { status, summary }),
  quarantines: () => request<Quarantine[]>("quarantines"),
  quarantine: (subjectType: string, subjectID: string, reason: string, incidentID = "") => send<Quarantine>("POST", "quarantines", { subject_type: subjectType, subject_id: subjectID, reason, incident_id: incidentID }),
  release: (id: string) => send<Quarantine>("POST", `quarantines/${segment(id)}/release`),
  testFirewall: (text: string) => send<FirewallTest>("POST", "firewall/test", { text }),
  supplyChain: () => request<SupplyChain>("supply-chain"),
  scanSupplyChain: () => send<{ advisories: number; new_findings: number }>("POST", "supply-chain/scan"),

  tools: () => request<ToolRegistry>("tools"),
  setToolPolicy: (name: string, mode: string, note: string) => send("PUT", `tools/${segment(name)}/policy`, { mode, note }),
  mcpServers: () => request<MCPServer[]>("mcp/servers"),
  addMCPServer: (name: string, url: string) => send<MCPServer>("POST", "mcp/servers", { name, url }),
  setMCPServerStatus: (id: string, status: "enabled" | "disabled") => send<MCPServer>("PATCH", `mcp/servers/${segment(id)}`, { status }),
  discoverMCP: (id: string) => send<MCPServer>("POST", `mcp/servers/${segment(id)}/discover`),
  pinMCP: (id: string, tools: string[]) => send<MCPServer>("POST", `mcp/servers/${segment(id)}/pin`, { tools }),
  data: () => request<DataCategory[]>("data"),
  exportURL: (category: string) => `/api/control-plane/platform/data?category=${segment(category)}`,
  network: () => request<NetworkView>("network"),
  addEgressRule: (host: string, note: string) => send("POST", "network/rules", { host, note }),
  removeEgressRule: (host: string) => send("DELETE", `network/rules/${segment(host)}`),
  topology: () => request<Topology>("topology"),
  graph: (days = 30) => request<InteractionGraph>(`graph?days=${days}`),
  fabric: () => request<Fabric>("fabric"),
  swarm: () => request<Swarm>("swarm"),

  drills: () => request<ChaosDrill[]>("chaos/drills"),
  startDrill: (kind: string, target: string, hypothesis: string, minutes: number) => send<ChaosDrill>("POST", "chaos/drills", { kind, target, hypothesis, minutes }),
  abortDrill: (id: string) => send<ChaosDrill>("POST", `chaos/drills/${segment(id)}/abort`),
  twin: () => request<Twin>("twin"),
  simulate: (scenario: Scenario) => send<SimulationResult>("POST", "simulations", scenario),
  redTeam: () => request<RedTeam>("red-team"),
  startRedTeam: (budgetUSD: number, cases: string[]) => send<{ id: string }>("POST", "red-team", { budget_usd: budgetUSD, cases }),
  integrations: () => request<Integrations>("integrations"),
  createWebhook: (url: string, eventTypes: string[]) => send<{ webhook: Webhook; secret: string }>("POST", "integrations/webhooks", { url, event_types: eventTypes }),
  setWebhookStatus: (id: string, status: "active" | "paused") => send("PATCH", `integrations/webhooks/${segment(id)}`, { status }),
  testWebhook: (id: string) => send<{ delivered: boolean; status: string; error?: string }>("POST", `integrations/webhooks/${segment(id)}/test`),
};
