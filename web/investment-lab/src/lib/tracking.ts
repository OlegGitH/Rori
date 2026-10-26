import type { InvestmentTracking } from "../types/investment";
export function statusDate(value: string | null | undefined, empty: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return empty;
  return new Date(value).toISOString().slice(0, 19).replace("T", " ") + " UTC";
}
function validScore(value: number | null | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 && value <= 1;
}
export function assessedScore(value: number | null | undefined, method: string | null | undefined): string {
  return method?.trim() && validScore(value) ? `${Math.round(value * 100)}%` : "Not assessed";
}
export function confidenceTrend(tracking?: InvestmentTracking): string {
  if (!tracking?.confidence_method?.trim() || !validScore(tracking.upside_probability) || !validScore(tracking.previous_upside_probability)) return "No comparable history";
  const change = (tracking.upside_probability - tracking.previous_upside_probability) * 100;
  if (Math.abs(change) < 0.05) return "Unchanged since previous assessment";
  return `${change > 0 ? "+" : "−"}${Math.abs(change).toFixed(1)} percentage points since previous assessment`;
}
export function dataLabel(tracking?: InvestmentTracking): string {
  if (!tracking) return "Status unavailable";
  if (tracking.data_state === "connected" && tracking.last_synced_at && Number.isFinite(Date.parse(tracking.last_synced_at))) return "Connected";
  if (tracking.data_state === "not_connected") return "Not connected";
  if (tracking.data_state === "stale") return "Sync out of date";
  if (tracking.data_state === "error") return "Connection error";
  return "Connection unverified";
}
