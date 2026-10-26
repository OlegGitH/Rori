import { activities, agents, approvals, certificates, missions, tools } from "@/mocks/control-plane";
import type { ControlPlaneSnapshot } from "@/types/control-plane";
import type { ControlPlaneService } from "./control-plane";

const copy = <T>(value: T): T => structuredClone(value);
export const demoSnapshot: ControlPlaneSnapshot = {
  source: "demo", backendStatus: "connecting", fetchedAt: "", agents, missions, activities, approvals, certificates,
	devices: [], deviceJobs: [],
	records: { projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [], evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [] },
	totals: { sessions: 4, runs: 17, jobs: 128, decisions: certificates.length, results: 92, evidence: 314, artifacts: 109, devices: 0, deviceJobs: 0 },
};
export const mockControlPlaneService: ControlPlaneService = {
  async getSnapshot() { return copy(demoSnapshot); },
  async listAgents() { return copy(agents); },
  async getAgent(id) { return copy(agents.find((agent) => agent.id === id) ?? null); },
  async listMissions() { return copy(missions); },
  async listActivity() { return copy(activities); },
  async listApprovals() { return copy(approvals); },
  async listTools() { return copy(tools); },
  async listCertificates() { return copy(certificates); },
  async actOnApproval() {},
  async controlAgent() {},
  async cancelRun() {},
  async resumeRun() {},
  async setRunBudget() { throw new Error("Run budgets need the live backend."); },
  async decide() {},
  async proposeDecision() { throw new Error("Decision proposals require the live backend."); },
  async launchMission() { throw new Error("Mission submission requires the live backend."); },
	async dispatchDeviceJob() { throw new Error("Device work requires the live backend."); },
	async cancelDeviceJob() {},
	async updateDevice() {},
};
