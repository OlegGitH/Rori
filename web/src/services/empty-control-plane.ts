import type { ControlPlaneSnapshot } from "@/types/control-plane";

/** No records or activity are inferred before the backend supplies a snapshot. */
export function emptyControlPlaneSnapshot(): ControlPlaneSnapshot {
  return {
    source: "live", backendStatus: "connecting", fetchedAt: "",
    agents: [], missions: [], activities: [], approvals: [], certificates: [],
    devices: [], deviceJobs: [], projectUsage: [],
    records: {
      projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [],
      evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [],
    },
    totals: { sessions: 0, runs: 0, jobs: 0, decisions: 0, results: 0, evidence: 0, artifacts: 0, devices: 0, deviceJobs: 0 },
  };
}
