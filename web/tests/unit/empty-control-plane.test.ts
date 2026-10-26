import { describe, expect, it } from "vitest";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";

describe("initial control-plane state", () => {
  it("never presents sample records or totals as live data", () => {
    const snapshot = emptyControlPlaneSnapshot();
    expect(snapshot).toMatchObject({ source: "live", backendStatus: "connecting", fetchedAt: "" });
    expect(Object.values(snapshot.totals).every((total) => total === 0)).toBe(true);
    expect(Object.values(snapshot.records).every((records) => records.length === 0)).toBe(true);
    for (const records of [snapshot.agents, snapshot.missions, snapshot.activities, snapshot.approvals, snapshot.certificates, snapshot.devices, snapshot.deviceJobs, snapshot.projectUsage]) {
      expect(records).toEqual([]);
    }
  });

  it("creates independent collections for each instance", () => {
    const first = emptyControlPlaneSnapshot();
    first.totals.runs = 1;
    first.records.runs.push({ id: "changed" } as never);
    const second = emptyControlPlaneSnapshot();
    expect(second.totals.runs).toBe(0);
    expect(second.records.runs).toEqual([]);
  });
});
