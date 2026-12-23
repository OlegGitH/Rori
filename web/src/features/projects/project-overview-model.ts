import type { BackendObjective, BackendProject } from "@/services/backend-types";

export function safeProjectURL(value: string) {
  try {
    const url = new URL(value);
    return ["https:", "http:"].includes(url.protocol) && !url.username && !url.password ? url.href : null;
  } catch { return null; }
}

const illustrations: Partial<Record<BackendProject["project_type"], string>> = {
  software_delivery: "software", research: "research", security_operations: "control", operations: "operations",
};

export function projectIllustration(project: Pick<BackendProject, "title" | "project_type">) {
  if (/\brori\b/i.test(project.title)) return "control";
  return illustrations[project.project_type] ?? "workspace";
}

export function objectiveProgress(projectID: string, objectives: BackendObjective[]) {
  const tracked = objectives.filter((objective) => objective.project_id === projectID && objective.status !== "archived");
  const completed = tracked.filter((objective) => objective.status === "completed").length;
  return { total: tracked.length, completed, percent: tracked.length ? Math.round(completed / tracked.length * 100) : null };
}

export function projectWebsiteLabel(project: BackendProject) {
  if (!safeProjectURL(project.application_url)) return "No website link";
  if (project.deployment_status === "not_deployed") return "Link saved · not deployed";
  return `${project.deployment_status.replaceAll("_", " ")} · recorded`;
}
