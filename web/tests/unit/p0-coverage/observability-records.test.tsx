// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { AuditPage, ReplayPage, ReputationPage, TracesPage } from "@/features/operations/live-observability-pages";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { BackendEventRecord, BackendRunRecord, ControlPlaneSnapshot } from "@/types/control-plane";
const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
const now = "2026-10-24T12:00:00Z";
const run = (id: string, status = "completed"): BackendRunRecord => ({ id, status, session_id: "session", project_id: "project", objective_id: null, message: `Request ${id}`, answer: "Saved answer", error: "", workflow_id: `workflow-${id}`, created_at: now });
const event = (id: number, seq: number | null, outcome = "succeeded", run_id: string | null = "one"): BackendEventRecord => ({ id, seq, run_id, actor: id === 1 ? "operator" : "worker", type: `operation-${id}`, record_id: `record-${id}`, outcome, data: { checkpoint: id }, created_at: `2026-10-24T12:00:0${id}Z` });
const metric = (name: string) => screen.getAllByText(name, { exact: true })[0].closest(".rounded-lg")?.querySelector("strong")?.textContent;
beforeEach(() => {
  control.snapshot = emptyControlPlaneSnapshot(); control.snapshot.backendStatus = "healthy";
  control.snapshot.records.runs = [run("one"), run("two", "failed")];
  control.snapshot.records.events = [event(2, 2, "failed"), event(1, 1), event(3, 1, "requested", "two"), event(4, null, "canceled", null)];
  control.snapshot.records.jobs = ["completed", "failed", "running"].map((status, i) => ({ id: `job-${i}`, ref: `JOB-${i}`, run_id: "one", objective: `Saved task ${i}`, assigned_role: "research", status, error: "", created_at: now, updated_at: now }));
  control.snapshot.records.artifacts = [{ id: "artifact", run_id: "one", job_id: "job-0", kind: "report", content: "Saved report", created_at: now }];
  window.history.replaceState({}, "", "/traces");
});
afterEach(cleanup);

describe("durable trace reconstruction", () => {
  it("orders only the selected run's events without mutating the saved snapshot", () => {
    const original = structuredClone(control.snapshot.records.events); render(<TracesPage />);
    const buttons = screen.getAllByRole("button"); expect(buttons.map(n => n.textContent)).toEqual([expect.stringContaining("operation-1"), expect.stringContaining("operation-2")]);
    expect(screen.getByText("2 events · 1.0s observed")).toBeDefined(); expect(control.snapshot.records.events).toEqual(original); expect(screen.queryByText("operation-3")).toBeNull();
  });
  it("inspects the actual selected event payload", () => { render(<TracesPage />); fireEvent.click(screen.getByRole("button", { name: /operation-2/ })); expect(screen.getByText(/"checkpoint": 2/)).toBeDefined(); expect(screen.getByText("Affected record").nextElementSibling?.textContent).toBe("record-2"); });
  it("opens a requested run and prevents previous event details leaking across it", async () => { window.history.replaceState({}, "", "/traces?run=two"); render(<TracesPage />); await screen.findByText("Request two"); expect(screen.queryByRole("button", { name: /operation-1/ })).toBeNull(); expect(screen.getByRole("button", { name: /operation-3/ })).toBeDefined(); fireEvent.change(screen.getByRole("combobox"), { target: { value: "one" } }); expect(screen.queryByRole("button", { name: /operation-3/ })).toBeNull(); });
  it("labels demonstration traces and zero-event runs without fabricated spans", () => { control.snapshot.source = "demo"; control.snapshot.records.events = []; render(<TracesPage />); expect(screen.getByText("Demo fallback")).toBeDefined(); expect(screen.getByText("No events are available for this run.")).toBeDefined(); expect(screen.getByText("0 events · 0.0s observed")).toBeDefined(); });
  it("handles a run event without a sequence using its list position and global inspector label", () => { control.snapshot.records.events = [event(1, null)]; render(<TracesPage />); expect(screen.getByText("#1")).toBeDefined(); expect(screen.getByText("global")).toBeDefined(); });
  it("renders empty run inventory honestly", () => { control.snapshot.records.runs = []; render(<TracesPage />); expect(screen.getByText("No durable runs are available.")).toBeDefined(); expect(screen.queryByText("Event inspector")).toBeNull(); });
});

describe("read-only black-box replay", () => {
  it("reconstructs saved jobs, artifacts, input and answer with no simulation authority", () => { render(<ReplayPage />); expect(screen.getByText("Saved answer")).toBeDefined(); expect(screen.getByText("artifact")).toBeDefined(); expect(screen.getByText("JOB-2")).toBeDefined(); expect(screen.getByText("workflow-one")).toBeDefined(); expect(screen.getByText("Read-only reconstruction")).toBeDefined(); expect((screen.getByRole("button", { name: "Simulation service required" }) as HTMLButtonElement).disabled).toBe(true); });
  it("switches to a failed run and displays only that run's terminal error", () => { control.snapshot.records.runs[1].error = "Provider authentication failed"; control.snapshot.records.runs[1].project_id = null; render(<ReplayPage />); fireEvent.change(screen.getByRole("combobox"), { target: { value: "two" } }); expect(screen.getByText("Terminal error")).toBeDefined(); expect(screen.getByText("Provider authentication failed")).toBeDefined(); expect(screen.getByText("Unscoped")).toBeDefined(); expect(screen.getByText("No specialist jobs.")).toBeDefined(); expect(screen.queryByText("artifact")).toBeNull(); expect(screen.queryByText("Saved answer")).toBeNull(); });
  it("does not show a terminal result for unfinished work", () => { control.snapshot.records.runs = [{ ...run("one", "running"), answer: "" }]; render(<ReplayPage />); expect(screen.queryByText("Durable answer")).toBeNull(); expect(screen.queryByText("Terminal error")).toBeNull(); });
  it("handles an empty replay inventory", () => { control.snapshot.records.runs = []; render(<ReplayPage />); expect(screen.getByText("No run is available to reconstruct.")).toBeDefined(); });
});

describe("audit receipts and measured reliability", () => {
  it("counts persisted outcomes and presents receipt provenance without inventing receipts", () => { render(<AuditPage />); expect(metric("Audit events loaded")).toBe("4"); expect(metric("Signed device receipts")).toBe("0"); expect(metric("Failed outcomes")).toBe("1"); expect(metric("Successful outcomes")).toBe("1"); expect(screen.getByText("No computer agent has returned a signed receipt.")).toBeDefined(); expect(screen.getAllByRole("link", { name: "Open run" })).toHaveLength(3); });
  it.each(["OPERATION-1", "operator", "record-1"])("filters audit records by %s without changing summary totals", query => { render(<AuditPage />); fireEvent.change(screen.getByLabelText("Search audit events"), { target: { value: query } }); expect(screen.getByText("operation-1")).toBeDefined(); expect(screen.queryByText("operation-2")).toBeNull(); expect(metric("Audit events loaded")).toBe("4"); });
  it("filters audit correlation by run ID and can show no matching events", () => { render(<AuditPage />); const search = screen.getByLabelText("Search audit events"); fireEvent.change(search, { target: { value: "two" } }); expect(screen.getByText("operation-3")).toBeDefined(); expect(screen.queryByText("operation-1")).toBeNull(); fireEvent.change(search, { target: { value: "absent" } }); expect(screen.queryByText("operation-3")).toBeNull(); });
  it("displays the saved signed payload, hash and device fingerprint", () => { control.snapshot.records.deviceReceipts = [{ id: "receipt", job_id: "device-job", device_id: "device", payload: { exit_code: 0 }, payload_hash: "sha256-fixture", signature: "signature-fixture", key_fingerprint: "fingerprint-fixture", created_at: now }]; render(<AuditPage />); expect(metric("Signed device receipts")).toBe("1"); expect(screen.getByText("sha256-fixture")).toBeDefined(); expect(screen.getByText("fingerprint-fixture")).toBeDefined(); expect(screen.getByText(/"exit_code": 0/)).toBeDefined(); });
  it("excludes unfinished runs from the terminal success rate", () => { control.snapshot.records.runs.push(run("three", "canceled"), run("four", "running")); render(<ReputationPage />); expect(metric("Completed runs")).toBe("1"); expect(metric("Terminal success rate")).toBe("33%"); expect(metric("Completed specialist jobs")).toBe("1"); expect(metric("Failed audit outcomes")).toBe("1"); expect(screen.getByText("Reputation service planned")).toBeDefined(); });
  it("does not infer reliability from zero observations", () => { control.snapshot = emptyControlPlaneSnapshot(); render(<ReputationPage />); expect(metric("Terminal success rate")).toBe("0%"); expect(metric("Completed runs")).toBe("0"); });
  it("reports full success only when every terminal run completed", () => { control.snapshot.records.runs = [run("one")]; render(<ReputationPage />); expect(metric("Terminal success rate")).toBe("100%"); });
});
