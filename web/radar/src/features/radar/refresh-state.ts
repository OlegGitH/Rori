import type { RadarRefreshState } from "@radar/types/radar";
// Compare server timestamps; a browser clock skew cannot release a live check.
export function interruptedRefresh(state: RadarRefreshState | null) {
  return state?.latest_refresh?.status === "running" &&
    Date.parse(state.generated_at) - Date.parse(state.latest_refresh.started_at) > 120_000;
}

export type SourceFreshness = { label: "Fresh" | "Aging" | "Stale" | "Not checked"; age: string; severity: "safe" | "info" | "warning" | "inactive" };

// A radar answers "what changed"; its value decays with the age of its last
// successful source check. Ages use server timestamps, like interruptedRefresh.
export function sourceFreshness(state: RadarRefreshState | null): SourceFreshness {
  const checked = state?.last_successful_check ? Date.parse(state.last_successful_check) : Number.NaN;
  const now = state ? Date.parse(state.generated_at) : Number.NaN;
  if (!Number.isFinite(checked) || !Number.isFinite(now)) return { label: "Not checked", age: "", severity: "inactive" };
  const hours = Math.max(0, (now - checked) / 3_600_000);
  const days = Math.floor(hours / 24);
  const age = hours < 1 ? "less than an hour ago" : hours < 48 ? `${Math.floor(hours)} hour${Math.floor(hours) === 1 ? "" : "s"} ago` : `${days} days ago`;
  if (hours < 24) return { label: "Fresh", age, severity: "safe" };
  if (hours < 24 * 7) return { label: "Aging", age, severity: "info" };
  return { label: "Stale", age, severity: "warning" };
}
