import { afterEach, describe, expect, it, vi } from "vitest";
import { browserControlPlaneService } from "@/services/browser-control-plane";
import { deviceEnrollmentService } from "@/services/device-enrollments";
import { vaultService } from "@/services/vault";
import { projectService } from "@/services/projects";
import { userAccessService } from "@/services/users";
import { loadProjectBoard } from "@/services/project-board";
import { workService } from "@/services/work";
import { emptyBrief } from "@/types/work";

const jsonResponse = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("browser service adapters", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("encodes record identifiers and sends state changes with no-store caching", async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(jsonResponse({})));
    vi.stubGlobal("fetch", fetchMock);
    await browserControlPlaneService.cancelRun("run/with spaces");
    expect(fetchMock).toHaveBeenCalledWith("/api/control-plane/runs/run%2Fwith%20spaces/cancel", expect.objectContaining({ method: "POST", cache: "no-store" }));
    await browserControlPlaneService.resumeRun("run/with spaces");
    expect(fetchMock).toHaveBeenCalledWith("/api/control-plane/runs/run%2Fwith%20spaces/resume", expect.objectContaining({ method: "POST", cache: "no-store" }));
  });

  it("surfaces the backend error message", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse({ error: "authority denied" }, 403)));
    await expect(browserControlPlaneService.decide("ADR-001", "accept")).rejects.toThrow("authority denied");
  });

  it("never places credential secrets in a URL", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: "cred-1" }));
    vi.stubGlobal("fetch", fetchMock);
    await vaultService.rotate("cred/a", "super-secret", "https://api.example.test");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/control-plane/vault/credentials/cred%2Fa/rotate");
    expect(url).not.toContain("super-secret");
    expect(JSON.parse(String(init.body))).toEqual({ secret: "super-secret", base_url: "https://api.example.test", workspace_id: "" });
  });

  it("serializes a bounded, typed device enrollment request", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: "enrollment-1" }));
    vi.stubGlobal("fetch", fetchMock);
    const input = { name: "Build Mac", capabilities: ["system.info"], workspace: "/work", server_url: "https://jarvis.test", expires_minutes: 15 };
    await deviceEnrollmentService.create(input);
    expect(fetchMock).toHaveBeenCalledWith("/api/control-plane/device-enrollments", expect.objectContaining({ method: "POST", body: JSON.stringify(input), cache: "no-store" }));
  });

  it("encodes project and objective identifiers", async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(jsonResponse({ id: "record-1" })));
    vi.stubGlobal("fetch", fetchMock);
    await projectService.update("PRJ/001", { status: "archived" });
    await projectService.updateObjective("OBJ 001", { status: "completed" });
    expect(fetchMock.mock.calls[0][0]).toBe("/api/control-plane/projects/PRJ%2F001");
    expect(fetchMock.mock.calls[1][0]).toBe("/api/control-plane/objectives/OBJ%20001");
  });

  it("handles empty token-revocation responses", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    await expect(userAccessService.revoke("token/id")).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith("/api/control-plane/user-tokens/token%2Fid", expect.objectContaining({ method: "DELETE" }));
  });

  it("submits missions and device controls through typed mutation endpoints", async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(jsonResponse({ id: "record-1", agents: [], missions: [], activities: [], approvals: [], certificates: [] })));
    vi.stubGlobal("fetch", fetchMock);
    const mission = { title: "Investigate", message: "Find the cause", model: "gpt-test", project_id: "PRJ-1" };
    await browserControlPlaneService.launchMission(mission);
    await browserControlPlaneService.dispatchDeviceJob({ device_id: "device-1", action: "workspace.read", input: { path: "README.md" }, timeout_seconds: 30 });
    await browserControlPlaneService.actOnApproval("approval/1", "approve");
    await browserControlPlaneService.updateDevice("device/1", "suspended");
    await browserControlPlaneService.cancelDeviceJob("job/1");
    expect(fetchMock.mock.calls.map((call) => call[0])).toEqual([
      "/api/control-plane/missions", "/api/control-plane/device-jobs", "/api/control-plane/approvals/approval%2F1/approve", "/api/control-plane/devices/device%2F1", "/api/control-plane/device-jobs/job%2F1/cancel",
    ]);
    expect(fetchMock.mock.calls[0][1]).toEqual(expect.objectContaining({ method: "POST", body: JSON.stringify(mission) }));
    expect(fetchMock.mock.calls[2][1]).toEqual(expect.objectContaining({ method: "POST" }));
    expect(fetchMock.mock.calls[3][1]).toEqual(expect.objectContaining({ method: "PATCH", body: JSON.stringify({ status: "suspended" }) }));
  });

  it("reads snapshot-backed collections and finds agents without sharing mutation state", async () => {
    const snapshot = { agents: [{ id: "agent-1", name: "Rori" }], missions: [{ id: "mission-1" }], activities: [{ id: "event-1" }], approvals: [{ id: "approval-1" }], certificates: [{ id: "ADR-1" }] };
    vi.stubGlobal("fetch", vi.fn().mockImplementation(() => Promise.resolve(jsonResponse(snapshot))));
    await expect(browserControlPlaneService.getAgent("agent-1")).resolves.toMatchObject({ name: "Rori" });
    await expect(browserControlPlaneService.getAgent("missing")).resolves.toBeNull();
    await expect(browserControlPlaneService.listMissions()).resolves.toHaveLength(1);
    await expect(browserControlPlaneService.listActivity()).resolves.toHaveLength(1);
    await expect(browserControlPlaneService.listApprovals()).resolves.toHaveLength(1);
    await expect(browserControlPlaneService.listCertificates()).resolves.toHaveLength(1);
    await expect(browserControlPlaneService.listTools()).resolves.toEqual([]);
  });

  it("rejects controls that the backend has not implemented", async () => {
    await expect(browserControlPlaneService.controlAgent("agent", "pause")).rejects.toThrow("does not expose agent control");
  });

  it("covers the typed CRUD adapters used by operational screens", async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url.endsWith("/test")) return Promise.resolve(jsonResponse({ status: "connected", model: "model", provider: "openai" }));
      if (init?.method === "DELETE" && url.includes("user-tokens")) return Promise.resolve(new Response(null, { status: 204 }));
      return Promise.resolve(jsonResponse({ id: "record-1", projects: [], objectives: [], runs: [] }));
    });
    vi.stubGlobal("fetch", fetchMock);

    await deviceEnrollmentService.list();
    await deviceEnrollmentService.revoke("enrollment/1");
    await projectService.list();
    await projectService.create({ title: "Project", description: "Description", project_type: "general" });
    await projectService.createObjective({ project_id: "project-1", title: "Objective", description: "Description" });
    await userAccessService.list();
    await userAccessService.create({ name: "Operator", email: "operator@example.test", role: "operator" });
    await userAccessService.update("user/1", { status: "suspended" });
    await userAccessService.tokens("user/1");
    await userAccessService.issue("user/1", { name: "CLI", expires_at: "2030-01-01T00:00:00Z" });
    await vaultService.list();
    await vaultService.create({ provider: "openai", label: "Primary", base_url: "", workspace_id: "", secret: "secret" });
    await vaultService.test("credential/1", "model");
    await vaultService.revoke("credential/1");
    await loadProjectBoard("project/1");
    await workService.list(20);
    await workService.get("work/1");
    await workService.create({ kind: "task", title: "Test task", project_id: "", parent_id: "", brief: emptyBrief() }, "stable-key");
    await workService.launch("work/1");

    expect(fetchMock.mock.calls.map((call) => call[0])).toContain("/api/control-plane/project-board/project%2F1");
    expect(fetchMock.mock.calls.map((call) => call[0])).toContain("/api/control-plane/work/work%2F1/launch");
  });

  it("uses safe fallback errors for malformed backend failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("not-json", { status: 500 })));
    await expect(deviceEnrollmentService.list()).rejects.toThrow("Request failed (500)");
    await expect(projectService.list()).rejects.toThrow("Project request failed (500)");
    await expect(vaultService.list()).rejects.toThrow("Credential vault request failed");
    await expect(loadProjectBoard("project")).rejects.toThrow("Project board request failed (500)");
  });
});
