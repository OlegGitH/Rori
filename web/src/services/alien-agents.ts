import type { AlienService } from "@/types/alien-agents";
async function request<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const response = await fetch(`/api/control-plane/platform/${path}`, { method, cache: "no-store", headers: { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (!response.ok) { const payload = await response.json().catch(() => ({})) as { error?: string }; throw new Error(payload.error || `Alien Agent request failed (${response.status})`); }
  return response.status === 204 ? undefined as T : response.json() as Promise<T>;
}
const part = encodeURIComponent;
export const alienService: AlienService = {
  agents: () => request("alien-agents"), createAgent: (input) => request("alien-agents", "POST", input),
  status: (id, status) => request(`alien-agents/${part(id)}`, "PATCH", { status }),
  tokens: (id) => request(`alien-agents/${part(id)}/tokens`), issueToken: (id, hours) => request(`alien-agents/${part(id)}/tokens`, "POST", { hours }),
  revokeToken: (agent, token) => request(`alien-agents/${part(agent)}/tokens/${part(token)}`, "DELETE"),
  tasks: () => request("alien-tasks"), assign: (input) => request("alien-tasks", "POST", input),
  context: (id) => request(`alien-tasks/${part(id)}`),
  review: (id, report, decision, note, key) => request(`alien-tasks/${part(id)}/review`, "POST", { report_id: report, decision, note, operation_key: key }),
  cancel: (id) => request(`alien-tasks/${part(id)}/cancel`, "POST"),
  projectContext: (id) => request(`alien-project-context/${part(id)}`),
  saveProjectContext: (id, content, version, key) => request(`alien-project-context/${part(id)}`, "POST", { ...content, base_version: version, operation_key: key }),
  handover: (id, agent, expectedAgent, note, key) => request(`alien-tasks/${part(id)}/handover`, "POST", { agent_id: agent, expected_agent_id: expectedAgent, note, operation_key: key }),
};
