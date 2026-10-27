import type { Severity } from "@/types/control-plane";

export interface RadarAgentRefresh {
  id: string; ref: string; status: "running" | "completed" | "failed"; jarvis_run_id: string | null; jarvis_run_status: string | null;
  item_count: number; summary: string; error: string; started_at: string; completed_at: string | null;
}

export interface RadarAgentState { generated_at: string; last_successful_check: string | null; latest_refresh: RadarAgentRefresh | null }

export type AgentStatus = { label: string; severity: Severity; detail: string };

// Ages use server timestamps so browser clock skew cannot misreport them.
export function sourceFreshness(state: RadarAgentState | null): AgentStatus {
  const checked = state?.last_successful_check ? Date.parse(state.last_successful_check) : Number.NaN;
  const now = state ? Date.parse(state.generated_at) : Number.NaN;
  if (!Number.isFinite(checked) || !Number.isFinite(now)) return { label: "Not checked", severity: "inactive", detail: "No successful source check yet" };
  const hours = Math.max(0, (now - checked) / 3_600_000);
  const days = Math.floor(hours / 24);
  const detail = hours < 1 ? "less than an hour ago" : hours < 48 ? `${Math.floor(hours)} hour${Math.floor(hours) === 1 ? "" : "s"} ago` : `${days} days ago`;
  if (hours < 24) return { label: "Fresh", severity: "safe", detail };
  if (hours < 24 * 7) return { label: "Aging", severity: "info", detail };
  return { label: "Stale", severity: "warning", detail };
}

const waiting = new Set(["paused", "blocked"]);
const finished = new Set(["completed", "failed", "canceled"]);

// The agent has two steps: a bounded source search, then a Rori mission that
// reviews what it found. The label names whichever step decides the outcome.
export function analysisStatus(state: RadarAgentState | null): AgentStatus {
  const latest = state?.latest_refresh;
  if (!state || !latest) return { label: "Not run yet", severity: "inactive", detail: "" };
  if (latest.status === "running") {
    const interrupted = Date.parse(state.generated_at) - Date.parse(latest.started_at) > 120_000;
    return interrupted
      ? { label: "Search interrupted", severity: "warning", detail: "Saved news is kept. Run the agent again to start a new check." }
      : { label: "Searching sources", severity: "info", detail: "" };
  }
  if (latest.status === "failed") return { label: "Search failed", severity: "critical", detail: latest.error };
  const run = latest.jarvis_run_status ?? "";
  if (run === "completed") return { label: "Analysis ready", severity: "safe", detail: "" };
  if (run === "failed") return { label: "Analysis failed", severity: "critical", detail: "Open the mission to see why." };
  if (run === "canceled") return { label: "Analysis canceled", severity: "inactive", detail: "" };
  if (waiting.has(run)) return { label: "Analysis waiting", severity: "warning", detail: "The mission is waiting. Open it to continue." };
  return { label: "Analysis running", severity: "info", detail: "" };
}

/** True while either step is still moving, so the panel can poll faster. */
export function agentBusy(state: RadarAgentState | null): boolean {
  const latest = state?.latest_refresh;
  if (!latest) return false;
  if (latest.status === "running") return analysisStatus(state).label === "Searching sources";
  return latest.status === "completed" && !finished.has(latest.jarvis_run_status ?? "") && !waiting.has(latest.jarvis_run_status ?? "");
}
