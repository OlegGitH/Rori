import type { BackendApproval, BackendDecision, BackendDeviceJob, BackendJob, BackendObjective, BackendProject, BackendRun, ProjectUsage } from "@/services/backend-types";
import type { WorkRecord } from "@/types/work";

export interface ProjectBoardSnapshot {
  project: BackendProject;
  objectives: BackendObjective[];
  work: WorkRecord[];
  runs: BackendRun[];
  jobs: BackendJob[];
  decisions: BackendDecision[];
  approvals: BackendApproval[];
  deviceJobs: BackendDeviceJob[];
  usage: ProjectUsage;
}

export async function loadProjectBoard(id: string): Promise<ProjectBoardSnapshot> {
  const response = await fetch(`/api/control-plane/project-board/${encodeURIComponent(id)}`, { cache: "no-store" });
  const payload = await response.json().catch(() => ({})) as ProjectBoardSnapshot & { error?: string };
  if (!response.ok) throw new Error(payload.error ?? `Project board request failed (${response.status})`);
  return payload;
}
