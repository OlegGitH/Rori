// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AgentDetailPage } from "@/features/agents/agent-detail-page";
import { mapSnapshot } from "@/services/control-plane-mapper";
import type { ControlPlaneSnapshot } from "@/types/control-plane";
import type { Finding } from "@/types/platform";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, cancelRun: vi.fn() }));
const platform = vi.hoisted(() => ({ findings: vi.fn(), quarantine: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/services/platform", () => ({ platform }));
vi.mock("@/features/platform/governance", () => ({ AuthorityPage: ({ subject }: { subject: string }) => <p>Authority for {subject}</p> }));

const ago = (s: number) => new Date(Date.now() - s * 1000).toISOString();
function fleet(): ControlPlaneSnapshot {
  const s = mapSnapshot({
    runs: [{ id: "run-1", session_id: "s", project_id: null, objective_id: null, status: "running", message: "Ship the release", answer: "", error: "", workflow_id: "w", created_at: ago(900), updated_at: ago(30) }],
    jobs: [
      { id: "job-research", ref: "JOB-1", run_id: "run-1", objective: "Collect sources", assigned_role: "research", status: "completed", error: "", created_at: ago(800), updated_at: ago(200) },
      { id: "job-critic", ref: "JOB-2", run_id: "run-1", objective: "Review sources", assigned_role: "critic", status: "running", error: "", created_at: ago(300), updated_at: ago(20) },
    ],
    events: [{ id: 7, run_id: "run-1", actor: "research", type: "tool.called", record_id: "r", outcome: "completed", data: {}, created_at: ago(100) }],
    decisions: [], approvals: [], deviceJobs: [],
    devices: [{ id: "dev-1", ref: "DEV-1", name: "Build Mac", hostname: "mac.local", platform: "darwin", version: "0.2", status: "active", capabilities: ["shell", "files"], key_fingerprint: "SHA256:abc", task_queue: "q", connection_mode: "https_pull", last_seen_at: ago(10), last_transfer_at: null, bytes_to_device: 0, bytes_from_device: 0, created_at: ago(9000), updated_at: ago(10) }],
    results: [{ id: "res-1", job_id: "job-research", report: { summary: "Sources gathered", findings: [], evidence: [], uncertainties: [], follow_ups: [] }, created_at: ago(150) }],
    evidence: [{ id: "ev-1", result_id: "res-1", kind: "supplied_source", content: "Vendor changelog excerpt", created_at: ago(150) }],
    artifacts: [{ id: "art-1", job_id: "job-research", run_id: "run-1", kind: "report", content: "Saved research report", created_at: ago(140) }],
    trust: [{ id: "research", label: "Research", kind: "role", risk: 42, risk_factors: [{ label: "Web access", points: 30 }], trust: 77, trust_factors: [{ label: "Accepted outcomes", points: 12 }], samples: 6 }],
    totals: { sessions: 1, runs: 1, jobs: 2, decisions: 0, results: 1, evidence: 1, artifacts: 1, devices: 1, deviceJobs: 0 },
  } as unknown as Parameters<typeof mapSnapshot>[0]);
  s.backendStatus = "healthy";
  return s;
}
const finding = (subject: string, status: Finding["status"]): Finding => ({ id: subject + status, ref: "FND-9", kind: "behavior" as Finding["kind"], rule: "egress", severity: "high", title: `Finding on ${subject}`, detail: "", subject_type: "role", subject_id: subject, run_id: null, evidence: null, status, occurrences: 1, incident_id: null, first_seen: ago(600), last_seen: ago(60) });
const tab = (name: string) => fireEvent.click(screen.getByRole("tab", { name }));

beforeEach(() => {
  vi.resetAllMocks();
  control.snapshot = fleet();
  platform.findings.mockResolvedValue([finding("research", "open"), finding("critic", "resolved")]);
  platform.quarantine.mockResolvedValue({});
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("agent detail", () => {
  it("shows absence of a score and attestation without implying low risk", () => {
    render(<AgentDetailPage id="agent-jarvis" />);
    expect(screen.getByText("Not scored")).toBeDefined();
    expect(screen.getByText("Not attested")).toBeDefined();
    expect(screen.queryByText("low", { exact: true })).toBeNull();
  });
  it("shows a specialist's passport, mission progress, persisted records and scores", () => {
    render(<AgentDetailPage id="job-research" />);
    expect(screen.getByRole("heading", { level: 1, name: "Research Agent" })).toBeDefined();
    expect(screen.getByText("job:JOB-1")).toBeDefined();
    // One of the run's two jobs has finished.
    expect(screen.getByText("1 of 2 delegated jobs finished")).toBeDefined();
    const records = screen.getByText("Persisted records").closest(".rounded-lg") as HTMLElement;
    for (const [label, value] of [["Jobs", "2"], ["Results", "1"], ["Evidence", "1"], ["Run events", "1"]]) expect(within(records).getByText(label).parentElement?.textContent).toBe(label + value);
    expect(screen.getByText("from 6 outcomes")).toBeDefined();
    expect(screen.getByText("Web access")).toBeDefined();
    expect(screen.getByText("moderate")).toBeDefined();
  });

  it("lists activity, evidence and memory records for its run", () => {
    render(<AgentDetailPage id="job-research" />);
    tab("Activity");
    expect(screen.getByText("tool.called")).toBeDefined();
    tab("Evidence");
    expect(screen.getByText("Vendor changelog excerpt")).toBeDefined();
    tab("Memory");
    expect(screen.getByText("Saved research report")).toBeDefined();
    tab("Configuration");
    expect(screen.getByText("Temporal activity")).toBeDefined();
    tab("Authority");
    expect(screen.getByText("Authority for research")).toBeDefined();
  });

  it("shows only open and closed findings that name this identity", async () => {
    render(<AgentDetailPage id="job-research" />);
    tab("Security");
    expect(await screen.findByText("Finding on research")).toBeDefined();
    expect(screen.queryByText("Finding on critic")).toBeNull();
    cleanup();
    render(<AgentDetailPage id="job-critic" />);
    tab("Security");
    expect(await screen.findByText("Finding on critic")).toBeDefined();
  });

  it("quarantines a specialist run only with a recorded reason", async () => {
    const prompt = vi.spyOn(window, "prompt").mockReturnValueOnce("   ").mockReturnValueOnce("Exfiltration suspected");
    render(<AgentDetailPage id="job-critic" />);
    fireEvent.click(screen.getByRole("button", { name: /Quarantine run/ }));
    expect(platform.quarantine).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /Quarantine run/ }));
    await waitFor(() => expect(platform.quarantine).toHaveBeenCalledWith("run", "run-1", "Exfiltration suspected"));
    expect(await screen.findByText("Run cancelled and recorded as quarantined.")).toBeDefined();
    expect(prompt).toHaveBeenCalledTimes(2);
  });

  it("quarantines a computer and cancels an active run", async () => {
    vi.spyOn(window, "prompt").mockReturnValue("Unexpected shell activity");
    render(<AgentDetailPage id="dev-1" />);
    expect(screen.getByText("SHA256:abc")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Quarantine computer/ }));
    await waitFor(() => expect(platform.quarantine).toHaveBeenCalledWith("device", "dev-1", "Unexpected shell activity"));
    expect(await screen.findByText("Computer suspended. Release it on the Quarantine page.")).toBeDefined();
    cleanup();
    render(<AgentDetailPage id="job-critic" />);
    fireEvent.click(screen.getByRole("button", { name: /Cancel run/ }));
    expect(control.cancelRun).toHaveBeenCalledWith("run-1");
  });

  it("contains Rori through limits rather than quarantine", () => {
    render(<AgentDetailPage id="agent-jarvis" />);
    expect(screen.queryByRole("button", { name: /Quarantine/ })).toBeNull();
    expect(screen.getByText("Rori is contained through autonomy limits and tool policies.")).toBeDefined();
    tab("Authority");
    expect(screen.getByText("Authority for jarvis")).toBeDefined();
  });

  it("explains a missing agent and empty records", () => {
    render(<AgentDetailPage id="nobody" />);
    expect(screen.getByText("No agent with this ID exists in this organization.")).toBeDefined();
    cleanup();
    control.snapshot.backendStatus = "connecting";
    render(<AgentDetailPage id="nobody" />);
    expect(screen.getByText("Loading agent…")).toBeDefined();
    cleanup();
    control.snapshot = fleet();
    render(<AgentDetailPage id="dev-1" />);
    tab("Activity");
    expect(screen.getByText("No activity records")).toBeDefined();
    expect(screen.getByText("This identity is not tied to a run.")).toBeDefined();
  });
});
