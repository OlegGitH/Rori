import type { BackendObjective, BackendProject } from "@/services/backend-types";

export function safeProjectURL(value: string) {
  try {
    const url = new URL(value);
    return ["https:", "http:"].includes(url.protocol) && !url.username && !url.password ? url.href : null;
  } catch { return null; }
}

export function projectIllustration(project: BackendProject) {
  const title = project.title.toLowerCase();
  if (title.includes("mobile") || title.includes("app studio")) return "mobile";
  if (title.includes("plugin")) return "plugins";
  if (title.includes("radar")) return "radar";
  if (title.includes("fly") || title.includes("neuro")) return "neural";
  if (title.includes("telegram") || title.includes("inbox")) return "inbox";
  if (title.includes("scientist")) return "science";
  if (title.includes("income")) return "income";
  if (title.includes("investment") || title.includes("stock")) return "investment";
  if (title.includes("jarvis") || title.includes("rori")) return "control";
  return "workspace";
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
