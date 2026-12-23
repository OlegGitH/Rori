import type { ControlPlaneSnapshot } from "@/types/control-plane";

type UsageRow = NonNullable<ControlPlaneSnapshot["projectUsage"]>[number];
type Activity = ControlPlaneSnapshot["activities"][number];

const usd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 });

// Estimates are shown to the cent; sub-cent precision implied accuracy the
// rate card does not have. A tiny non-zero cost stays visible as "<$0.01".
export function formatEstimatedCost(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "$0.00";
  return value < 0.01 ? "<$0.01" : usd.format(value);
}

// Projects with recorded usage, largest estimated cost first, each with its
// share of the portfolio cost. Projects with no usage are returned separately
// so test fixtures and planning-only projects do not bury the real spend.
export function rankProjectUsage(rows: UsageRow[]) {
  const total = rows.reduce((sum, row) => sum + row.estimated_cost_usd, 0);
  const active = rows
    .filter((row) => row.total_tokens > 0 || row.estimated_cost_usd > 0)
    .sort((a, b) => b.estimated_cost_usd - a.estimated_cost_usd || b.total_tokens - a.total_tokens || a.project_ref.localeCompare(b.project_ref))
    .map((row) => ({ row, share: total > 0 ? Math.round((row.estimated_cost_usd / total) * 100) : 0 }));
  const idle = rows.filter((row) => row.total_tokens <= 0 && row.estimated_cost_usd <= 0);
  return { active, idle };
}

// Heartbeats prove liveness, not work; they are shown on the topology and
// readiness checks. The stream keeps actions a person may need to inspect.
export function operationalActivities(activities: Activity[]) {
  const isHeartbeat = (event: Activity) => /(^|\.)heartbeat$/.test(event.action);
  return { shown: activities.filter((event) => !isHeartbeat(event)), hiddenHeartbeats: activities.filter(isHeartbeat).length };
}
