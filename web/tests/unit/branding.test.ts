import { describe, expect, it } from "vitest";
import manifest from "../../src/app/manifest";
import { AUTH_COOKIE } from "../../src/lib/auth";
import { mapSnapshot } from "../../src/services/control-plane-mapper";

describe("Rori product identity", () => {
  it("uses the new mobile name while preserving installed app identity", () => {
    const app = manifest();
    expect(app).toMatchObject({ id: "/mobile", name: "Rori Mission Control", short_name: "Rori", start_url: "/mobile" });
    expect(app.description).toContain("Rori account");
    expect(AUTH_COOKIE).toBe("jarvis_access");
  });

  it("renames the executive without changing its stable agent identifier", () => {
    const snapshot = mapSnapshot({ runs: [], jobs: [], events: [], decisions: [], approvals: [], devices: [], deviceJobs: [], totals: { sessions: 0, runs: 0, jobs: 0, decisions: 0, results: 0, evidence: 0, artifacts: 0, devices: 0, deviceJobs: 0 } });
    expect(snapshot.agents[0]).toMatchObject({ id: "agent-jarvis", name: "Rori", type: "Orchestrator" });
  });
});
