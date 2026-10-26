import { describe, expect, it } from "vitest";
import { demoSnapshot, mockControlPlaneService } from "@/services/mock-control-plane";

describe("mock control-plane contract", () => {
  it("returns isolated snapshots so callers cannot mutate fixtures", async () => {
    const first = await mockControlPlaneService.getSnapshot();
    first.agents[0].name = "mutated";
    const second = await mockControlPlaneService.getSnapshot();
    expect(second.agents[0].name).toBe(demoSnapshot.agents[0].name);
  });

  it("rejects operations that require a live backend", async () => {
    await expect(mockControlPlaneService.launchMission({ title: "test", message: "test" })).rejects.toThrow("live backend");
    await expect(mockControlPlaneService.dispatchDeviceJob({ device_id: "device", action: "system.info", input: {} })).rejects.toThrow("live backend");
  });
});
