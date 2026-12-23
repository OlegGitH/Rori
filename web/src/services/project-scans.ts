import type { ProjectScanConfig, ProjectScanService } from "@/types/project-scans";

async function request<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const response = await fetch(`/api/control-plane/platform/project-scans${path}`, {
    method, cache: "no-store", headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.ok) {
    const result = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(result.error || `Project scan request failed (${response.status})`);
  }
  return response.status === 204 ? undefined as T : response.json() as Promise<T>;
}

// The page consumes this typed service, so it can also be used with a test adapter.
export const projectScans: ProjectScanService = {
  agents: () => request(""),
  reports: (id) => request(`/reports${id ? `?agent_id=${encodeURIComponent(id)}` : ""}`),
  save: (config: ProjectScanConfig, id) => request(id ? `/${encodeURIComponent(id)}` : "", id ? "PUT" : "POST", config),
  remove: (id) => request(`/${encodeURIComponent(id)}`, "DELETE"),
  scan: (id) => request(`/${encodeURIComponent(id)}/scan`, "POST"),
};
