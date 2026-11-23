import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { dashboardViewModel } from "@/features/dashboard/dashboard-view-model";
import { mapSnapshot } from "@/services/control-plane-mapper";
import type { BackendApproval, BackendDecision, BackendDevice, BackendDeviceJob, BackendEvent, BackendJob, BackendRun } from "@/services/backend-types";

const now = "2026-09-18T12:00:00.000Z";
const totals = { sessions: 1, runs: 1, jobs: 1, decisions: 1, results: 1, evidence: 2, artifacts: 1, devices: 1, deviceJobs: 1 };

const run: BackendRun = {
  id: "run-1", session_id: "session-1", project_id: "project-1", objective_id: null,
  status: "running", message: "Investigate the failed production deployment", answer: "", error: "",
  workflow_id: "run/run-1", created_at: "2026-09-18T11:50:00.000Z", updated_at: "2026-09-18T11:59:30.000Z",
};
const job: BackendJob = {
  id: "job-1", ref: "JOB-001", run_id: run.id, objective: "Review deployment logs", assigned_role: "engineering",
  status: "completed", error: "", result_id: "result-1", created_at: "2026-09-18T11:51:00.000Z", updated_at: "2026-09-18T11:58:00.000Z",
};
const event: BackendEvent = {
  id: 8, run_id: run.id, seq: 4, actor: "worker", type: "model.failed", record_id: "call-1",
  outcome: "failed", data: {}, created_at: "2026-09-18T11:58:30.000Z",
};
const decision: BackendDecision = {
  id: "decision-1", ref: "ADR-001", project_id: "project-1", run_id: run.id,
  title: "Hold deployment", recommendation: "Do not deploy until the regression is fixed", rationale: "Regression evidence",
  status: "accepted", supersedes_id: null, accepted_at: "2026-09-18T11:59:00.000Z",
  created_at: "2026-09-18T11:57:00.000Z", updated_at: "2026-09-18T11:59:00.000Z",
  evidence_ids: ["evidence-1", "evidence-2"], result_ids: ["result-1"],
};
const device: BackendDevice = {
  id: "device-1", ref: "DEV-001", name: "Build Mac", hostname: "mac.local", platform: "darwin/arm64", version: "0.2.0",
  status: "active", capabilities: ["system.info", "command.run"], key_fingerprint: "SHA256:test", task_queue: "jarvis-device-device-1",
  connection_mode: "https_pull", last_seen_at: "2026-09-18T11:59:45.000Z", last_transfer_at: null,
  bytes_to_device: 0, bytes_from_device: 0, created_at: "2026-09-18T10:00:00.000Z", updated_at: "2026-09-18T11:59:45.000Z",
};
const deviceJob: BackendDeviceJob = {
  id: "device-job-1", ref: "DJB-001", device_id: device.id, project_id: null, objective_id: null, action: "system.info",
  required_capability: "system.info", input: {}, output: null, status: "running", error: "", timeout_seconds: 60,
  workflow_id: "device-job/device-job-1", receipt_id: null, started_at: now, finished_at: null, created_at: now, updated_at: now,
};
const approval: BackendApproval = {
  id: "approval-1", ref: "APR-001", requested_by: "owner", action: "command.run", resource_type: "device", resource_id: device.id,
  proposal: { device_id: device.id, action: "command.run", input: { argv: ["git", "status"] } }, proposal_hash: "a".repeat(64),
  policy: "POL-DEVICE-COMMAND-01", risk_score: 72, blast_radius: "One registered computer", justification: "Run an allowlisted executable",
  status: "pending", decided_by: null, decided_at: null, device_job_id: null, created_at: now, updated_at: now,
};

describe("mapSnapshot", () => {
  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(now); });
  afterEach(() => vi.useRealTimers());

  it("maps durable backend records into an operational snapshot", () => {
    const trust = [
      { id: `device:${device.id}`, label: device.name, kind: "computer", risk: 48, risk_factors: [{ label: "Can run commands", points: 30 }], trust: null, trust_factors: [], samples: 1 },
      { id: job.assigned_role, label: "Research", kind: "specialist", risk: 20, risk_factors: [], trust: 91, trust_factors: [{ label: "Critic accepted work", points: 6 }], samples: 12 },
    ];
    const snapshot = mapSnapshot({ runs: [run], jobs: [job], events: [event], decisions: [decision], approvals: [approval], devices: [device], deviceJobs: [deviceJob], trust, totals });

    expect(snapshot).toMatchObject({ source: "live", backendStatus: "healthy", totals });
    expect(snapshot.agents[0]).toMatchObject({ name: "Rori", status: "active", runId: "run-1", lastActive: "30s" });
    expect(snapshot.agents.find((agent) => agent.id === device.id)).toMatchObject({ status: "active", task: "running", risk: 48, trust: null, samples: 1 });
    expect(snapshot.agents.find((agent) => agent.id === job.id)).toMatchObject({ type: "Specialist", status: "idle", publicKey: "job:JOB-001", risk: 20, trust: 91 });
    expect(snapshot.missions[0]).toMatchObject({ completion: 95, agents: 2 });
    expect(snapshot.activities[0]).toMatchObject({ agent: "Rori Worker", severity: "critical", risk: 82, time: "11:58:30" });
    expect(snapshot.certificates[0]).toMatchObject({ id: "ADR-001", status: "accepted", confidence: null, approval: "accepted" });
    expect(snapshot.certificates[0].hash).toMatch(/^sha256:[a-f0-9]{16}…$/);
    expect(snapshot.approvals[0]).toMatchObject({ id: "APR-001", recordId: "approval-1", policy: "POL-DEVICE-COMMAND-01", risk: 72, proposalHash: "a".repeat(64) });
    expect(snapshot.approvals[0].proposal).toEqual(approval.proposal);
  });

  it("returns an idle orchestrator when no durable work exists", () => {
    const snapshot = mapSnapshot({ runs: [], jobs: [], events: [], decisions: [], approvals: [], devices: [], deviceJobs: [], totals: { ...totals, runs: 0, jobs: 0, decisions: 0, devices: 0, deviceJobs: 0 } });
    expect(snapshot.agents).toHaveLength(1);
    expect(snapshot.agents[0]).toMatchObject({ status: "idle", mission: "No submitted run", task: "Waiting for work", lastActive: "—" });
  });

  it("maps failed, canceled, pending, suspended, and offline states", () => {
    const failedRun = { ...run, status: "failed" as const, error: "provider refused" };
    const canceledEvent = { ...event, id: 9, outcome: "canceled" as const };
    const requestedEvent = { ...event, id: 10, outcome: "requested" as const };
    const pendingDevice = { ...device, status: "pending" as const, last_seen_at: null };
    const suspendedDevice = { ...device, id: "device-2", status: "suspended" as const };
    const offlineDevice = { ...device, id: "device-3", last_seen_at: "2026-09-18T10:00:00.000Z" };
    const snapshot = mapSnapshot({ runs: [failedRun], jobs: [{ ...job, status: "failed", error: "bad report" }], events: [canceledEvent, requestedEvent], decisions: [{ ...decision, status: "rejected" }], approvals: [{ ...approval, status: "approved" }], devices: [pendingDevice, suspendedDevice, offlineDevice], deviceJobs: [], totals });
    // Unscored identities show no invented numbers.
    expect(snapshot.agents[0]).toMatchObject({ status: "idle", risk: 0, trust: null });
    expect(snapshot.agents.find((agent) => agent.id === "job-1")).toMatchObject({ status: "failed", trust: null, attestation: "Not attested" });
    expect(snapshot.agents.find((agent) => agent.id === "device-1")).toMatchObject({ status: "idle", attestation: "Pending verification" });
    expect(snapshot.agents.find((agent) => agent.id === "device-2")).toMatchObject({ status: "suspended", attestation: "Suspended" });
    expect(snapshot.agents.find((agent) => agent.id === "device-3")).toMatchObject({ status: "offline" });
    expect(snapshot.activities.map((item) => [item.severity, item.risk])).toEqual([["elevated", 58], ["warning", 35]]);
    expect(snapshot.certificates[0]).toMatchObject({ status: "rejected", risk: 66 });
    expect(snapshot.approvals).toEqual([]);
  });
  it("rejects future-dated heartbeats as online evidence", () => {
    const future = { ...device, last_seen_at: "2026-09-18T12:01:00.000Z" };
    const snapshot = mapSnapshot({ runs: [], jobs: [], events: [], decisions: [], approvals: [], devices: [future], deviceJobs: [], totals });
    expect(snapshot.agents.find(agent => agent.id === future.id)?.status).toBe("offline");
  });

  it("does not fabricate confidence from evidence links or an approval payload", () => {
    const snapshot = mapSnapshot({ runs: [], jobs: [], events: [], decisions: [decision], approvals: [approval], devices: [], deviceJobs: [], totals });
    expect(snapshot.certificates[0].confidence).toBeNull();
    expect(snapshot.approvals[0].confidence).toBeNull();
  });

  it("does not call a bearer-authenticated or registered identity runtime-attested", () => {
    const snapshot = mapSnapshot({ runs: [run], jobs: [job], events: [], decisions: [], approvals: [], devices: [device], deviceJobs: [], totals });
    expect(snapshot.agents.every(agent => agent.attestation === "Not attested")).toBe(true);
  });

  it("counts only recently connected active devices in the dashboard", () => {
    const devices = [device, { ...device, id: "future", last_seen_at: "2026-09-18T12:01:00.000Z" }, { ...device, id: "stale", last_seen_at: "2026-09-18T11:58:00.000Z" }, { ...device, id: "disabled", status: "revoked" as const }];
    const snapshot = mapSnapshot({ runs: [], jobs: [], events: [], decisions: [], approvals: [], devices, deviceJobs: [], totals });
    const view = dashboardViewModel(snapshot, null);
    expect(view.onlineDevices).toBe(1);
    expect(view.posture).toBe("No failures in loaded records");
  });

});
