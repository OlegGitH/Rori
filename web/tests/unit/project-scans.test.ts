import { afterEach, describe, expect, it, vi } from "vitest";
import { editableScanConfig, newScanConfig } from "@/features/project-scans/scan-config";
import { projectScans } from "@/services/project-scans";

describe("project scan configuration and service", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("starts paused with no implicit project scope", () => {
    expect(newScanConfig("security")).toMatchObject({ kind: "security", enabled: false, project_ids: [], interval_minutes: 15 });
  });
  it("sends only editable fields and copies targets", () => {
    const config = { ...newScanConfig(), project_ids: ["p1"], lease_token: "private", organization_id: "forged" };
    const editable = editableScanConfig(config);
    expect(editable).not.toHaveProperty("lease_token");
    expect(editable).not.toHaveProperty("organization_id");
    editable.project_ids.push("p2");
    expect(config.project_ids).toEqual(["p1"]);
  });
  it("queues a scan and encodes identifiers", async () => {
    const mocked = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "queued" })));
    vi.stubGlobal("fetch", mocked);
    await projectScans.scan("scan/id");
    expect(mocked).toHaveBeenCalledWith("/api/control-plane/platform/project-scans/scan%2Fid/scan", expect.objectContaining({ method: "POST" }));
  });
  it("reports backend failures instead of substituting demonstration reports", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: "database unavailable" }), { status: 503 })));
    await expect(projectScans.reports()).rejects.toThrow("database unavailable");
  });
  it("removes configuration without expecting a response body", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(projectScans.remove("s1")).resolves.toBeUndefined();
  });
});
