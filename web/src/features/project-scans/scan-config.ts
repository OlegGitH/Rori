import type { ProjectScanConfig, ProjectScanKind } from "@/types/project-scans";

export const scanKinds: { kind: ProjectScanKind; title: string; description: string }[] = [
  { kind: "tasks", title: "Task watcher", description: "Find failed or stalled runs, planned work, and pending approvals." },
  { kind: "spend", title: "Spend watcher", description: "Track saved token usage, estimated cost, and missing model prices." },
  { kind: "security", title: "Security watcher", description: "Review open findings linked to the selected projects and their runs." },
];

export function newScanConfig(kind: ProjectScanKind = "tasks"): ProjectScanConfig {
  return { name: scanKinds.find((item) => item.kind === kind)!.title, kind, enabled: false,
    project_ids: [], interval_minutes: 15, lookback_hours: 24, stale_hours: 24, cost_threshold_usd: 10 };
}

// Extract only editable fields; timestamps and lease state never enter requests.
export function editableScanConfig(config: ProjectScanConfig): ProjectScanConfig {
  return { name: config.name, kind: config.kind, enabled: config.enabled, project_ids: [...config.project_ids],
    interval_minutes: config.interval_minutes, lookback_hours: config.lookback_hours,
    stale_hours: config.stale_hours, cost_threshold_usd: config.cost_threshold_usd };
}
