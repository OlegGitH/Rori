import type { ControlPlaneSnapshot } from "@/types/control-plane";
import type { ControlPlaneService } from "./control-plane";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane${path}`, {
    ...init,
    cache: "no-store",
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(payload.error ?? `Control-plane request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}
const getSnapshot = (signal?: AbortSignal) => request<ControlPlaneSnapshot>("/snapshot", { signal });

export const browserControlPlaneService: ControlPlaneService = {
  getSnapshot,
  async listAgents() { return (await getSnapshot()).agents; },
  async getAgent(id) { return (await getSnapshot()).agents.find((agent) => agent.id === id) ?? null; },
  async listMissions() { return (await getSnapshot()).missions; },
  async listActivity() { return (await getSnapshot()).activities; },
  async listApprovals() { return (await getSnapshot()).approvals; },
  async listTools() { return []; },
  async listCertificates() { return (await getSnapshot()).certificates; },
  actOnApproval: (id, action) => request<void>(`/approvals/${encodeURIComponent(id)}/${encodeURIComponent(action)}`, { method: "POST" }),
  async controlAgent() { throw new Error("The backend does not expose agent control operations yet."); },
  cancelRun: (id) => request<void>(`/runs/${encodeURIComponent(id)}/cancel`, { method: "POST" }),
  resumeRun: (id) => request<void>(`/runs/${encodeURIComponent(id)}/resume`, { method: "POST" }),
  setRunBudget: (id, limitUSD) => request(`/runs/${encodeURIComponent(id)}/budget`, { method: "PATCH", body: JSON.stringify({ limit_usd: limitUSD }) }),
  decide: (id, action) => request<void>(`/decisions/${encodeURIComponent(id)}/${action}`, { method: "POST" }),
  proposeDecision: (input) => request<void>("/decisions", { method: "POST", body: JSON.stringify(input) }),
  launchMission: (input) => request<{ id: string; session_id: string; status: string; workflow_id: string }>("/missions", { method: "POST", body: JSON.stringify(input) }),
	dispatchDeviceJob: (input) => request("/device-jobs", { method: "POST", body: JSON.stringify(input) }),
	cancelDeviceJob: (id) => request<void>(`/device-jobs/${encodeURIComponent(id)}/cancel`, { method: "POST" }),
	updateDevice: (id, status) => request<void>(`/devices/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify({ status }) }),
};
