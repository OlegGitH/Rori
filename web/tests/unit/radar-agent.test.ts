import { describe, expect, it } from "vitest";
import { agentBusy, analysisStatus, sourceFreshness, type RadarAgentRefresh, type RadarAgentState } from "@/features/projects/radar-agent";

const now = "2026-10-27T12:00:00Z";
const refresh = (patch: Partial<RadarAgentRefresh>): RadarAgentRefresh => ({
  id: "r1", ref: "RFR-004", status: "completed", jarvis_run_id: "run-1", jarvis_run_status: "queued", item_count: 23,
  summary: "", error: "", started_at: "2026-10-27T11:59:30Z", completed_at: "2026-10-27T11:59:40Z", ...patch,
});
const state = (latest: RadarAgentRefresh | null, checked: string | null = "2026-10-27T11:59:40Z"): RadarAgentState => ({ generated_at: now, last_successful_check: checked, latest_refresh: latest });

describe("radar agent status", () => {
  it("ages the last successful source check by server time", () => {
    expect(sourceFreshness(state(null, null)).label).toBe("Not checked");
    expect(sourceFreshness(state(null, "2026-10-27T05:00:00Z"))).toMatchObject({ label: "Fresh", detail: "7 hours ago" });
    expect(sourceFreshness(state(null, "2026-10-24T12:00:00Z"))).toMatchObject({ label: "Aging", detail: "3 days ago" });
    expect(sourceFreshness(state(null, "2026-09-28T13:10:22Z"))).toMatchObject({ label: "Stale", severity: "warning", detail: "28 days ago" });
  });

  it("names the step that decides the outcome", () => {
    expect(analysisStatus(state(null)).label).toBe("Not run yet");
    expect(analysisStatus(state(refresh({ status: "running", jarvis_run_id: null, jarvis_run_status: null }))).label).toBe("Searching sources");
    expect(analysisStatus(state(refresh({ status: "running", started_at: "2026-10-27T11:50:00Z" }))).label).toBe("Search interrupted");
    expect(analysisStatus(state(refresh({ status: "failed", error: "Radar source search failed" })))).toMatchObject({ label: "Search failed", detail: "Radar source search failed" });
    expect(analysisStatus(state(refresh({ jarvis_run_status: "running" }))).label).toBe("Analysis running");
    expect(analysisStatus(state(refresh({ jarvis_run_status: "completed" }))).severity).toBe("safe");
    expect(analysisStatus(state(refresh({ jarvis_run_status: "failed" }))).label).toBe("Analysis failed");
    expect(analysisStatus(state(refresh({ jarvis_run_status: "paused" }))).label).toBe("Analysis waiting");
  });

  it("polls only while a step is still moving", () => {
    expect(agentBusy(state(refresh({ jarvis_run_status: "queued" })))).toBe(true);
    expect(agentBusy(state(refresh({ status: "running", jarvis_run_status: null })))).toBe(true);
    expect(agentBusy(state(refresh({ jarvis_run_status: "completed" })))).toBe(false);
    expect(agentBusy(state(refresh({ jarvis_run_status: "paused" })))).toBe(false);
    expect(agentBusy(state(refresh({ status: "running", started_at: "2026-10-27T11:50:00Z" })))).toBe(false);
  });
});
