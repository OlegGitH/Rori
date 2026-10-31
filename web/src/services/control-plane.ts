import type { ActivityEvent, Agent, Approval, BackendDeviceJob, ControlPlaneSnapshot, DecisionCertificate, Mission, ToolRecord } from "@/types/control-plane";
import type { BackendDeviceJobSubmission } from "@/services/backend-types";

export interface ControlPlaneService {
  getSnapshot(signal?: AbortSignal): Promise<ControlPlaneSnapshot>;
  listAgents(): Promise<Agent[]>;
  getAgent(id: string): Promise<Agent | null>;
  listMissions(): Promise<Mission[]>;
  listActivity(): Promise<ActivityEvent[]>;
  listApprovals(): Promise<Approval[]>;
  listTools(): Promise<ToolRecord[]>;
  listCertificates(): Promise<DecisionCertificate[]>;
  actOnApproval(id: string, action: "approve" | "deny"): Promise<void>;
  controlAgent(id: string, action: string): Promise<void>;
  cancelRun(id: string): Promise<void>;
  resumeRun(id: string): Promise<void>;
  setRunBudget(id: string, limitUSD: number): Promise<{ limit_usd: number | null; limit_tokens: number | null; spent_usd: number; spent_tokens: number }>;
  decide(id: string, action: "accept" | "reject" | "supersede"): Promise<void>;
  proposeDecision(input: { title: string; recommendation: string; rationale: string; project_id?: string; evidence_ids: string[]; result_ids: string[]; supersedes_id?: string }): Promise<void>;
  launchMission(input: { title: string; message: string; model?: string; project_id?: string; objective_id?: string }): Promise<{ id: string; session_id: string; status: string; workflow_id: string }>;
	dispatchDeviceJob(input: { device_id: string; action: BackendDeviceJob["action"]; input: Record<string, unknown>; timeout_seconds?: number; project_id?: string; objective_id?: string }): Promise<BackendDeviceJobSubmission>;
	cancelDeviceJob(id: string): Promise<void>;
	updateDevice(id: string, status: "active" | "suspended" | "revoked"): Promise<void>;
}
