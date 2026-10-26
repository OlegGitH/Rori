// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { useDevicesPage } from "@/features/devices/use-devices-page";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { DeviceEnrollment } from "@/types/auth";
import type { ControlPlaneSnapshot } from "@/types/control-plane";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, dispatchDeviceJob: vi.fn(), cancelDeviceJob: vi.fn(), updateDevice: vi.fn() }));
const enrollments = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), revoke: vi.fn() }));
const installer = vi.hoisted(() => ({ createDeviceInstaller: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/services/device-enrollments", () => ({ deviceEnrollmentService: enrollments }));
vi.mock("@/services/device-installer", () => installer);

const fetchedAt = "2026-10-25T12:00:00Z";
const seconds = (n: number) => new Date(Date.parse(fetchedAt) - n * 1000).toISOString();
const device = (id: string, status: string, seen: number | null) => ({ id, ref: id, name: id, hostname: `${id}.local`, platform: "darwin", version: "0.2", status, capabilities: [], key_fingerprint: "fp", task_queue: "q", connection_mode: "https_pull", last_seen_at: seen === null ? null : seconds(seen), last_transfer_at: null, bytes_to_device: 0, bytes_from_device: 0, created_at: fetchedAt, updated_at: fetchedAt });
const enrollment = (id: string, patch: Partial<DeviceEnrollment> = {}): DeviceEnrollment => ({ id, ref: `ENR-${id}`, name: `Mac ${id}`, capabilities: ["system.info"], workspace: "~/Projects", server_url: "http://127.0.0.1:3000", temporal_address: "", temporal_namespace: "", status: "pending", expires_at: fetchedAt, ...patch } as DeviceEnrollment);

beforeEach(() => {
  vi.resetAllMocks();
  const s = emptyControlPlaneSnapshot(); s.fetchedAt = fetchedAt;
  s.devices = [device("pending-1", "pending", null), device("stale", "active", 600), device("online", "active", 30)] as ControlPlaneSnapshot["devices"];
  control.snapshot = s;
  enrollments.list.mockResolvedValue([enrollment("old")]);
  installer.createDeviceInstaller.mockReturnValue({ content: "#!/bin/sh", mediaType: "text/x-shellscript", fileName: "install-jarvis-device.sh" });
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:installer"), revokeObjectURL: vi.fn() }));
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("computer agents page state", () => {
  it("selects only active computers and derives online status from the snapshot time", async () => {
    const { result } = renderHook(() => useDevicesPage());
    await waitFor(() => expect(result.current.enrollments).toHaveLength(1));
    expect(result.current.usableDevices.map((d) => d.id)).toEqual(["stale", "online"]);
    expect(result.current.selected).toBe("stale");
    expect([...result.current.online]).toEqual(["online"]);
    act(() => result.current.setDeviceID("online"));
    expect(result.current.selected).toBe("online");
    // A pending computer cannot be selected; the first usable one stays selected.
    act(() => result.current.setDeviceID("pending-1"));
    expect(result.current.selected).toBe("stale");
    await waitFor(() => expect(result.current.provision.server_url).toBe(window.location.origin));
  });

  it("loads action templates and rejects invalid JSON before dispatching", async () => {
    const { result } = renderHook(() => useDevicesPage());
    act(() => result.current.chooseAction("command.run"));
    expect(JSON.parse(result.current.input)).toEqual({ argv: ["git", "status", "--short"], cwd: "" });
    act(() => result.current.setInput("{not json"));
    await act(async () => { await result.current.submit(); });
    expect(result.current.message).toBe("Input must be a valid JSON object.");
    expect(control.dispatchDeviceJob).not.toHaveBeenCalled();
  });

  it("distinguishes a submitted job from a command waiting for approval", async () => {
    control.dispatchDeviceJob.mockResolvedValueOnce({ id: "job-1", ref: "DJ-1" }).mockResolvedValueOnce({ id: "appr-1", ref: "APR-1", proposal_hash: "h" }).mockRejectedValueOnce(new Error("Device offline"));
    const { result } = renderHook(() => useDevicesPage());
    await act(async () => { await result.current.submit(); });
    expect(control.dispatchDeviceJob).toHaveBeenCalledWith({ device_id: "stale", action: "system.info", input: {} });
    expect(result.current.message).toBe("Submitted DJ-1. The worker may finish after you leave this page.");
    act(() => result.current.chooseAction("command.run"));
    await act(async () => { await result.current.submit(); });
    expect(result.current.message).toBe("Approval APR-1 is pending. The command will become a device job only after explicit approval.");
    await act(async () => { await result.current.submit(); });
    expect(result.current.message).toBe("Device offline");
    expect(result.current.busy).toBe(false);
  });

  it("provisions a computer, downloads its installer and clears the name", async () => {
    enrollments.create.mockResolvedValue(enrollment("new"));
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
    const { result } = renderHook(() => useDevicesPage());
    act(() => result.current.setProvision({ ...result.current.provision, name: "Build Mac" }));
    act(() => result.current.toggleCapability("command.run"));
    act(() => result.current.toggleCapability("workspace.read"));
    await act(async () => { await result.current.provisionDevice({ preventDefault: () => undefined } as never); });
    expect(enrollments.create.mock.calls[0][0]).toMatchObject({ name: "Build Mac", capabilities: ["system.info", "workspace.list", "command.run"] });
    expect(result.current.enrollments.map((e) => e.id)).toEqual(["new", "old"]);
    expect(installer.createDeviceInstaller).toHaveBeenCalledWith(expect.objectContaining({ id: "new" }), "unix");
    expect(click).toHaveBeenCalledTimes(1);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:installer");
    expect(result.current.provision.name).toBe("");
  });

  it("reports provisioning and installer failures", async () => {
    enrollments.create.mockRejectedValueOnce(new Error("Enrollment limit reached"));
    const { result } = renderHook(() => useDevicesPage());
    await act(async () => { await result.current.provisionDevice({ preventDefault: () => undefined } as never); });
    expect(result.current.provisionError).toBe("Enrollment limit reached");
    expect(result.current.provisioning).toBe(false);
    installer.createDeviceInstaller.mockImplementationOnce(() => { throw new Error("Enrollment token expired"); });
    act(() => result.current.downloadInstaller(enrollment("old")));
    expect(result.current.provisionError).toBe("Enrollment token expired");
  });

  it("switches installer defaults between Unix and Windows", () => {
    const { result } = renderHook(() => useDevicesPage());
    act(() => result.current.changeInstallerPlatform("windows"));
    expect(result.current.installerPlatform).toBe("windows");
    expect(result.current.provision.workspace).toBe("C:\\ProgramData\\JARVIS\\workspace");
    act(() => result.current.changeInstallerPlatform("unix"));
    expect(result.current.provision.workspace).toBe("~/Projects");
  });

  it("marks a revoked enrollment, and reports a failed revocation instead of failing silently", async () => {
    enrollments.revoke.mockResolvedValueOnce({}).mockRejectedValueOnce(new Error("Enrollment already used"));
    const { result } = renderHook(() => useDevicesPage());
    await waitFor(() => expect(result.current.enrollments).toHaveLength(1));
    await act(async () => { await result.current.revokeEnrollment("old"); });
    expect(result.current.enrollments[0].status).toBe("revoked");
    await act(async () => { await result.current.revokeEnrollment("old"); });
    expect(result.current.provisionError).toBe("Could not revoke the enrollment: Enrollment already used");
  });
});
