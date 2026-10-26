import { describe, expect, it } from "vitest";
import { dashboardViewModel, formatCost, formatTokens } from "@/features/dashboard/dashboard-view-model";
import { activeDeviceJob, deviceEnrollmentExpired, formatDeviceBytes } from "@/features/devices/use-devices-page";
import { boardSeverity, formatBoardMoney, formatBoardTokens, projectBoardItems } from "@/features/projects/project-board-model";
import { demoSnapshot } from "@/services/mock-control-plane";
import type { ProjectBoardSnapshot } from "@/services/project-board";
import type { BackendProjectRecord, ControlPlaneSnapshot } from "@/types/control-plane";
import { emptyBrief } from "@/types/work";

const now = "2026-09-30T12:00:00Z";

function project(id = "project-one"): BackendProjectRecord {
  return {
    id,
    ref: "PRJ-001",
    owner_id: "owner-one",
    title: "Reliability",
    description: "Durable execution",
    status: "active",
    project_type: "software_delivery",
    development_status: "testing",
    deployment_status: "online",
    version: "0.2.0",
    repository_url: "",
    application_url: "",
    logs_url: "",
    created_at: now,
    updated_at: now,
  };
}

describe("dashboard view model", () => {
  it("derives portfolio metrics without mutating the snapshot", () => {
    const snapshot = structuredClone(demoSnapshot);
    snapshot.projectUsage = [
      { project_id: "one", project_ref: "PRJ-001", project_title: "One", input_tokens: 80, output_tokens: 20, total_tokens: 100, estimated_cost_usd: 0.12, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: ["JarvisRunV2"] },
      { project_id: "two", project_ref: "PRJ-002", project_title: "Two", input_tokens: 150, output_tokens: 50, total_tokens: 200, estimated_cost_usd: 0.34, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [] },
    ];

    const view = dashboardViewModel(snapshot, null);

    expect(view.portfolioTokens).toBe(300);
    expect(view.portfolioCost).toBeCloseTo(0.46);
    expect(view.agents).toHaveLength(snapshot.agents.length);
    expect(snapshot.projectUsage).toHaveLength(2);
    expect(formatTokens(1234567)).toBe("1,234,567");
    expect(formatCost(0.50744)).toBe("$0.5074");
  });

  it("keeps runs, jobs, evidence, events and devices inside the selected project", () => {
    const selected = project();
    const snapshot = structuredClone(demoSnapshot) as ControlPlaneSnapshot;
    snapshot.records.projects = [selected, project("project-two")];
    snapshot.records.runs = [
      { id: "run-one", session_id: "session-one", project_id: selected.id, objective_id: null, status: "completed", message: "one", answer: "done", error: "", workflow_id: "run-one", created_at: now },
      { id: "run-two", session_id: "session-two", project_id: "project-two", objective_id: null, status: "failed", message: "two", answer: "", error: "failed", workflow_id: "run-two", created_at: now },
    ];
    snapshot.records.jobs = [
      { id: "job-one", ref: "JOB-001", run_id: "run-one", objective: "one", assigned_role: "research", status: "completed", error: "", created_at: now, updated_at: now },
      { id: "job-two", ref: "JOB-002", run_id: "run-two", objective: "two", assigned_role: "research", status: "failed", error: "failed", created_at: now, updated_at: now },
    ];
    snapshot.records.results = [
      { id: "result-one", job_id: "job-one", report: { summary: "", findings: [], evidence: [], uncertainties: [], follow_ups: [] }, created_at: now },
      { id: "result-two", job_id: "job-two", report: { summary: "", findings: [], evidence: [], uncertainties: [], follow_ups: [] }, created_at: now },
    ];
    snapshot.records.evidence = [
      { id: "evidence-one", result_id: "result-one", kind: "supplied", content: "log", created_at: now },
      { id: "evidence-two", result_id: "result-two", kind: "unverified_model_knowledge", content: "guess", created_at: now },
    ];
    snapshot.records.events = [
      { id: 1, run_id: "run-one", seq: 1, actor: "worker", type: "completed", record_id: "run-one", outcome: "succeeded", data: {}, created_at: now },
      { id: 2, run_id: "run-two", seq: 1, actor: "worker", type: "failed", record_id: "run-two", outcome: "failed", data: {}, created_at: now },
    ];
    snapshot.deviceJobs = [
      { id: "device-job-one", ref: "DJB-001", device_id: "device-one", project_id: selected.id, objective_id: null, action: "system.info", required_capability: "system.info", input: {}, output: null, status: "completed", error: "", timeout_seconds: 30, workflow_id: "device-job-one", receipt_id: null, started_at: now, finished_at: now, created_at: now, updated_at: now },
    ];
    snapshot.devices = [
      { id: "device-one", ref: "DEV-001", name: "Mac", hostname: "mac", platform: "darwin", version: "1", status: "active", capabilities: ["system.info"], key_fingerprint: "key", task_queue: "device-one", connection_mode: "https_pull", last_seen_at: now, last_transfer_at: now, bytes_to_device: 0, bytes_from_device: 0, created_at: now, updated_at: now },
      { id: "device-two", ref: "DEV-002", name: "PC", hostname: "pc", platform: "windows", version: "1", status: "active", capabilities: ["system.info"], key_fingerprint: "key", task_queue: "device-two", connection_mode: "https_pull", last_seen_at: now, last_transfer_at: now, bytes_to_device: 0, bytes_from_device: 0, created_at: now, updated_at: now },
    ];

    const view = dashboardViewModel(snapshot, selected);

    expect(view.scopedRuns.map((item) => item.id)).toEqual(["run-one"]);
    expect(view.scopedJobs.map((item) => item.id)).toEqual(["job-one"]);
    expect(view.scopedEvidence.map((item) => item.id)).toEqual(["evidence-one"]);
    expect(view.scopedEvents.map((item) => item.id)).toEqual([1]);
    expect(view.scopedDevices.map((item) => item.id)).toEqual(["device-one"]);
    expect(view.template?.title).toBe("Software Delivery — Command Center");
  });
});

describe("project board view model", () => {
  it("maps work, delegated jobs and approvals into operator columns", () => {
    const board: ProjectBoardSnapshot = {
      project: project(),
      objectives: [{ id: "objective-one", ref: "OBJ-001", project_id: "project-one", title: "Ship", description: "", status: "active", created_at: now, updated_at: now }],
      work: [{ id: "work-one", ref: "TSK-001", kind: "task", title: "Test recovery", project_id: "project-one", parent_id: null, brief: { ...emptyBrief(), outcome: "Prove recovery" }, prompt: "", created_by: "owner", created_at: now, run_id: "run-one", status: "running" }],
      runs: [{ id: "run-one", session_id: "session-one", project_id: "project-one", objective_id: null, status: "running", message: "Test recovery", answer: "", error: "", workflow_id: "run-one", created_at: now }],
      jobs: [{ id: "job-one", ref: "JOB-001", run_id: "run-one", objective: "Inspect logs", assigned_role: "critic", status: "completed", error: "", created_at: now, updated_at: now }],
      decisions: [],
      approvals: [{ id: "approval-one", ref: "APR-001", requested_by: "jarvis", action: "deploy", resource_type: "project", resource_id: "project-one", proposal: {}, proposal_hash: "hash", policy: "POL-1", risk_score: 40, blast_radius: "staging", justification: "Release tested build", status: "pending", decided_by: null, decided_at: null, device_job_id: null, created_at: now, updated_at: now }],
      deviceJobs: [],
      usage: { orchestration: { orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: ["JarvisRunV2"], openclaw: false, hermes: false }, totals: { input_tokens: 80, output_tokens: 20, total_tokens: 100, estimated_cost_usd: 0.1, unpriced_input_tokens: 0, unpriced_output_tokens: 0 }, runs: [], models: [], rate_card: "test", cost_note: "estimated" },
    };

    const items = projectBoardItems(board);

    expect(items.find((item) => item.id === "work-one")).toMatchObject({ column: "active", orchestration: "Rori · Temporal" });
    expect(items.find((item) => item.id === "job-one")).toMatchObject({ column: "done", orchestration: "Rori delegation" });
    expect(items.find((item) => item.id === "approval-one")).toMatchObject({ column: "approval", orchestration: "Policy gate" });
    expect(items.some((item) => item.kind === "mission")).toBe(false);
    expect(boardSeverity("failed")).toBe("critical");
    expect(boardSeverity("waiting_provider")).toBe("elevated");
    expect(formatBoardTokens(668352)).toBe("668.4K");
    expect(formatBoardMoney(0.0049)).toBe("$0.0049");
  });
});

describe("device view model", () => {
  it("classifies jobs, enrollment expiry and byte counts deterministically", () => {
    const enrollment = { id: "enrollment-one", ref: "ENR-001", name: "Mac", capabilities: [], workspace: "~/Projects", server_url: "http://localhost", temporal_address: "", temporal_namespace: "", status: "pending" as const, expires_at: "2026-09-30T12:01:00Z", created_at: now };

    expect(activeDeviceJob("running")).toBe(true);
    expect(activeDeviceJob("completed")).toBe(false);
    expect(deviceEnrollmentExpired(enrollment, Date.parse("2026-09-30T12:00:59Z"))).toBe(false);
    expect(deviceEnrollmentExpired(enrollment, Date.parse("2026-09-30T12:01:00Z"))).toBe(true);
    expect(formatDeviceBytes(512)).toBe("512 B");
    expect(formatDeviceBytes(2048)).toBe("2.0 KB");
    expect(formatDeviceBytes(2 * 1024 * 1024)).toBe("2.0 MB");
  });
});
