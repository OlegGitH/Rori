// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { DevicesPage } from "@/features/devices/devices-page";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { DeviceEnrollment } from "@/types/auth";
import type { BackendDevice, BackendDeviceJob, ControlPlaneSnapshot } from "@/types/control-plane";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, dispatchDeviceJob: vi.fn(), cancelDeviceJob: vi.fn(), updateDevice: vi.fn() }));
const enrollments = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), revoke: vi.fn() }));
const installer = vi.hoisted(() => ({ createDeviceInstaller: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/services/device-enrollments", () => ({ deviceEnrollmentService: enrollments }));
vi.mock("@/services/device-installer", () => installer);

const fetchedAt = "2026-10-25T12:00:00Z";
const seconds = (n: number) => new Date(Date.parse(fetchedAt) - n * 1000).toISOString();
const fingerprint = "SHA256:abcdefghijklmnopqrstuvwxyz0123456789";
const device = (id: string, status: BackendDevice["status"], seen: number | null, patch: Partial<BackendDevice> = {}): BackendDevice => ({ id, ref: `DEV-${id}`, name: `Mac ${id}`, hostname: `${id}.local`, platform: "darwin", version: "0.2", status, capabilities: ["system.info"], key_fingerprint: fingerprint, task_queue: "q", connection_mode: "https_pull", last_seen_at: seen === null ? null : seconds(seen), last_transfer_at: null, bytes_to_device: 0, bytes_from_device: 0, created_at: fetchedAt, updated_at: fetchedAt, ...patch });
const job = (id: string, status: BackendDeviceJob["status"], patch: Partial<BackendDeviceJob> = {}): BackendDeviceJob => ({ id, ref: `DJ-${id}`, device_id: "online", project_id: null, objective_id: null, action: "system.info", required_capability: "system.info", input: { path: id }, output: null, status, error: "", timeout_seconds: 60, workflow_id: "w", receipt_id: null, started_at: null, finished_at: null, created_at: fetchedAt, updated_at: fetchedAt, ...patch });
const enrollment = (id: string, patch: Partial<DeviceEnrollment> = {}): DeviceEnrollment => ({ id, ref: `ENR-${id}`, name: `Laptop ${id}`, capabilities: ["system.info"], workspace: "~/Projects", server_url: "http://localhost", temporal_address: "", temporal_namespace: "", status: "pending", expires_at: "2026-10-25T12:15:00Z", created_at: fetchedAt, ...patch });
const card = (name: string) => screen.getByText(name).closest(".rounded-lg") as HTMLElement;

beforeEach(() => {
  vi.resetAllMocks();
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.fetchedAt = fetchedAt;
  snapshot.source = "demo";
  snapshot.devices = [
    device("pending", "pending", null),
    device("online", "active", 30, { capabilities: ["system.info", "command.run"], bytes_to_device: 2048, bytes_from_device: 3 * 1024 * 1024, last_transfer_at: seconds(40) }),
    device("offline", "active", 600, { connection_mode: "temporal_activity" }),
    device("paused", "suspended", 900),
    device("gone", "revoked", 9000),
  ];
  snapshot.deviceJobs = [
    job("done", "completed", { output: { ok: true }, receipt_id: "RCPT-1" }),
    job("bad", "failed", { error: "Path escapes the workspace" }),
    job("live", "running"),
    job("stopping", "cancel_requested"),
    job("stopped", "canceled"),
  ];
  control.snapshot = snapshot;
  enrollments.list.mockResolvedValue([enrollment("used", { status: "consumed", code: "c1" }), enrollment("open", { code: "c2" }), enrollment("late", { expires_at: "2026-10-25T11:00:00Z" })]);
  enrollments.create.mockImplementation(async (input: { name: string }) => enrollment("new", { name: input.name, code: "c3" }));
  enrollments.revoke.mockResolvedValue(undefined);
  installer.createDeviceInstaller.mockReturnValue({ content: "#!/bin/sh", mediaType: "text/x-shellscript", fileName: "install.sh" });
  control.dispatchDeviceJob.mockResolvedValue({ id: "a1", ref: "APR-1", proposal_hash: "h" });
  vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:installer");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => undefined);
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("computer agents page", () => {
  it("shows each computer's lifecycle, identity, transport and the actions its state allows", async () => {
    render(<DevicesPage />);
    expect(screen.getByText("Demo")).toBeDefined();
    const pending = card("Mac pending");
    expect(within(pending).getByText("pending")).toBeDefined();
    expect(within(pending).getByText(fingerprint)).toBeDefined();
    expect(within(pending).getByText("Waiting for activation")).toBeDefined();
    fireEvent.click(within(pending).getByRole("button", { name: /Verify and activate/ }));

    const online = card("Mac online");
    expect(within(online).getByText("online")).toBeDefined();
    expect(within(online).getByText(`${fingerprint.slice(0, 24)}…`)).toBeDefined();
    expect(within(online).getByText(/↓ 2\.0 KB jobs · ↑ 3\.0 MB results · /)).toBeDefined();
    expect(within(online).getByText("command.run")).toBeDefined();
    fireEvent.click(within(online).getByRole("button", { name: /Suspend/ }));

    const offline = card("Mac offline");
    expect(within(offline).getByText("offline")).toBeDefined();
    expect(within(offline).getByText("Legacy transport")).toBeDefined();
    expect(within(offline).getByText("↓ 0 B jobs · ↑ 0 B results")).toBeDefined();

    fireEvent.click(within(card("Mac paused")).getByRole("button", { name: "Restore" }));
    fireEvent.click(within(card("Mac paused")).getByRole("button", { name: "Revoke" }));
    expect(within(card("Mac gone")).queryAllByRole("button")).toHaveLength(0);
    expect(control.updateDevice.mock.calls).toEqual([["pending", "active"], ["online", "suspended"], ["paused", "active"], ["paused", "revoked"]]);
    await screen.findByText("ENR-used");
  });

  it("lists durable jobs with results, errors, receipts and cancellation only while active", async () => {
    render(<DevicesPage />);
    expect(screen.getByText("5 recorded")).toBeDefined();
    const row = (ref: string) => screen.getByText(ref).closest(".p-4") as HTMLElement;
    expect(within(row("DJ-done")).getByText('{"ok":true}')).toBeDefined();
    expect(within(row("DJ-done")).getByText("Verified receipt RCPT-1")).toBeDefined();
    expect(within(row("DJ-bad")).getByText("Path escapes the workspace")).toBeDefined();
    expect(within(row("DJ-live")).getByText('{"path":"live"}')).toBeDefined();
    expect(["DJ-done", "DJ-bad", "DJ-live", "DJ-stopping", "DJ-stopped"].map((ref) => within(row(ref)).queryByRole("button", { name: /Cancel/ }) !== null)).toEqual([false, false, true, false, false]);
    fireEvent.click(within(row("DJ-live")).getByRole("button", { name: /Cancel/ }));
    expect(control.cancelDeviceJob).toHaveBeenCalledWith("live");
    await screen.findByText("ENR-used");
  });

  it("dispatches to an active computer and labels command proposals", async () => {
    render(<DevicesPage />);
    const deviceSelect = screen.getByRole("combobox", { name: "Device" });
    expect(within(deviceSelect).getAllByRole("option").map((o) => o.textContent)).toEqual(["Mac online · DEV-online", "Mac offline · DEV-offline"]);
    fireEvent.change(deviceSelect, { target: { value: "offline" } });
    fireEvent.change(screen.getByRole("combobox", { name: "Capability" }), { target: { value: "command.run" } });
    expect(JSON.parse((screen.getByRole("textbox", { name: "Action input" }) as HTMLTextAreaElement).value)).toEqual({ argv: ["git", "status", "--short"], cwd: "" });
    fireEvent.click(screen.getByRole("button", { name: /Request command approval/ }));
    expect(await screen.findByText("Approval APR-1 is pending. The command will become a device job only after explicit approval.")).toBeDefined();
    expect(control.dispatchDeviceJob).toHaveBeenCalledWith({ device_id: "offline", action: "command.run", input: { argv: ["git", "status", "--short"], cwd: "" } });
    fireEvent.change(screen.getByRole("combobox", { name: "Capability" }), { target: { value: "workspace.read" } });
    expect(screen.getByRole("button", { name: /Dispatch asynchronous job/ })).toBeDefined();
  });

  it("provisions a computer when the form's button is pressed", async () => {
    render(<DevicesPage />);
    await waitFor(() => expect((screen.getByRole("textbox", { name: "Public Rori URL" }) as HTMLInputElement).value).toBe(window.location.origin));
    fireEvent.click(screen.getByRole("button", { name: "Windows" }));
    expect((screen.getByRole("textbox", { name: "Workspace" }) as HTMLInputElement).value).toBe("C:\\ProgramData\\JARVIS\\workspace");
    expect(screen.getByText("Windows ready:")).toBeDefined();
    fireEvent.change(screen.getByPlaceholderText("Computer name"), { target: { value: "Build PC" } });
    const create = screen.getByRole("button", { name: /Create and download agent/ }) as HTMLButtonElement;
    for (const name of ["system.info", "workspace.list", "workspace.read"]) fireEvent.click(screen.getByRole("checkbox", { name }));
    expect(create.disabled).toBe(true);
    fireEvent.click(screen.getByRole("checkbox", { name: "workspace.list" }));
    // Regression: the shared Button defaults to type="button", so this click used to do nothing.
    expect(create.type).toBe("submit");
    fireEvent.click(create);
    await waitFor(() => expect(enrollments.create).toHaveBeenCalledWith({ name: "Build PC", capabilities: ["workspace.list"], workspace: "C:\\ProgramData\\JARVIS\\workspace", server_url: window.location.origin, expires_minutes: 15 }));
    expect(await screen.findByText("ENR-new")).toBeDefined();
    expect(installer.createDeviceInstaller).toHaveBeenCalledWith(expect.objectContaining({ id: "new" }), "windows");
    expect((screen.getByPlaceholderText("Computer name") as HTMLInputElement).value).toBe("");
    fireEvent.click(screen.getByRole("button", { name: "macOS / Linux" }));
    expect(screen.getByText("macOS / Linux ready:")).toBeDefined();
  });

  it("shows provisioning failures and manages saved enrollments", async () => {
    enrollments.create.mockRejectedValueOnce(new Error("Enrollment limit reached"));
    render(<DevicesPage />);
    const entry = (ref: string) => (screen.getByText(ref).parentElement as HTMLElement);
    await screen.findByText("ENR-used");
    expect(within(entry("ENR-used")).getByText("consumed")).toBeDefined();
    expect(within(entry("ENR-late")).getByText("expired")).toBeDefined();
    expect(within(entry("ENR-late")).queryByTitle("Download agent again")).toBeNull();
    fireEvent.click(within(entry("ENR-used")).getByTitle("Download agent again"));
    expect(installer.createDeviceInstaller).toHaveBeenCalledWith(expect.objectContaining({ id: "used" }), "unix");
    fireEvent.click(within(entry("ENR-open")).getByTitle("Revoke enrollment"));
    await waitFor(() => expect(within(entry("ENR-open")).getByText("revoked")).toBeDefined());
    expect(within(entry("ENR-open")).queryByTitle("Revoke enrollment")).toBeNull();
    fireEvent.change(screen.getByPlaceholderText("Computer name"), { target: { value: "Build PC" } });
    fireEvent.click(screen.getByRole("button", { name: /Create and download agent/ }));
    expect(await screen.findByText("Enrollment limit reached")).toBeDefined();
  });

  it("explains the empty states and disables dispatch without an active computer", () => {
    control.snapshot = { ...emptyControlPlaneSnapshot(), source: "live" };
    enrollments.list.mockResolvedValue([]);
    render(<DevicesPage />);
    expect(screen.getByText("Live")).toBeDefined();
    expect(screen.getByText("No computer agents connected")).toBeDefined();
    expect(screen.getByText("No device work has been submitted.")).toBeDefined();
    expect((screen.getByRole("button", { name: /Dispatch asynchronous job/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
