import type { BackendObjective, BackendProject, BackendRun, DeploymentStatus, DevelopmentStatus, ProjectType } from "@/services/backend-types";

export interface ProjectPortfolio {
  projects: BackendProject[];
  objectives: BackendObjective[];
  runs: BackendRun[];
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane${path}`, {
    ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(payload.error ?? `Project request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

export const projectService = {
  list: () => request<ProjectPortfolio>("/projects"),
  create: (input: { title: string; description: string; project_type: ProjectType }) => request<BackendProject>("/projects", { method: "POST", body: JSON.stringify(input) }),
  update: (id: string, input: { title?: string; description?: string; status?: BackendProject["status"]; project_type?: ProjectType; development_status?: DevelopmentStatus; deployment_status?: DeploymentStatus; version?: string; repository_url?: string; application_url?: string; logs_url?: string }) => request<BackendProject>(`/projects/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(input) }),
  createObjective: (input: { project_id: string; title: string; description: string }) => request<BackendObjective>("/objectives", { method: "POST", body: JSON.stringify(input) }),
  updateObjective: (id: string, input: { status: BackendObjective["status"] }) => request<BackendObjective>(`/objectives/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(input) }),
};
