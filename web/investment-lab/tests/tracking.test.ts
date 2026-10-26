import { describe, expect, it, vi, afterEach } from "vitest";
import { assessedScore, confidenceTrend, dataLabel, statusDate } from "../src/lib/tracking";
import { HTTPIdeaService } from "../src/services/ideas";
import type { InvestmentTracking } from "../src/types/investment";
const unknown: InvestmentTracking = {
  data_state: "not_connected", data_provider: null, model_state: "not_run", model: null,
  last_synced_at: null, last_analysis_at: null, price_outlook: "not_assessed",
  upside_probability: null, previous_upside_probability: null, analysis_confidence: null,
  confidence_method: null, horizon: "Months", status_checked_at: "2026-10-07T13:00:00Z", reason: "No adapter",
};
describe("monitoring truth and score semantics", () => {
  it("keeps a status check distinct from a successful market sync", () => {
    expect(statusDate(unknown.last_synced_at, "Never synced")).toBe("Never synced");
    expect(statusDate(unknown.status_checked_at, "Not checked")).toBe("2026-10-07 13:00:00 UTC");
    expect(dataLabel(unknown)).toBe("Not connected");
  });
  it("requires a recorded sync before claiming a connection", () => {
    expect(dataLabel({ ...unknown, data_state: "connected" })).toBe("Connection unverified");
    expect(dataLabel({ ...unknown, data_state: "connected", last_synced_at: "invalid" })).toBe("Connection unverified");
    expect(dataLabel({ ...unknown, data_state: "connected", last_synced_at: unknown.status_checked_at })).toBe("Connected");
  });
  it("does not substitute invented telemetry for absent or stale records", () => {
    expect(dataLabel()).toBe("Status unavailable");
    expect(dataLabel({ ...unknown, data_state: "stale" })).toBe("Sync out of date");
    expect(statusDate("invalid", "Never synced")).toBe("Never synced");
    expect(confidenceTrend(unknown)).toBe("No comparable history");
  });
  it.each([null, undefined, NaN, Infinity, -0.1, 1.1])("rejects unsupported confidence %s", (score) => {
    expect(assessedScore(score, "Calibrated evaluation")).toBe("Not assessed");
  });
  it("requires a stated assessment method and separates quality from price probability", () => {
    expect(assessedScore(0.88, null)).toBe("Not assessed");
    expect(assessedScore(0.88, " ")).toBe("Not assessed");
    expect(assessedScore(0.42, "Price model backtest")).toBe("42%");
    expect(assessedScore(0.88, "Evidence review rubric")).toBe("88%");
  });
  it("uses percentage points for changes, including decreasing and unchanged outlook", () => {
    const score = { ...unknown, confidence_method: "Same calibrated model/horizon", upside_probability: 0.6, previous_upside_probability: 0.5 };
    expect(confidenceTrend(score)).toBe("+10.0 percentage points since previous assessment");
    expect(confidenceTrend({ ...score, upside_probability: 0.4 })).toBe("−10.0 percentage points since previous assessment");
    expect(confidenceTrend({ ...score, upside_probability: 0.5 })).toBe("Unchanged since previous assessment");
  });
});
describe("status service", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("reads authenticated metadata without submitting a model request", async () => {
    const request = vi.fn().mockResolvedValue(new Response(JSON.stringify(unknown), { status: 200 }));
    vi.stubGlobal("fetch", request);
    expect(await new HTTPIdeaService().status("card-id")).toEqual(unknown);
    expect(request).toHaveBeenCalledWith("/api/ideas/card-id/status", expect.objectContaining({ cache: "no-store" }));
  });
  it.each([[401, "Session expired"], [429, "rate limited"], [503, "Status unavailable"]])("reports HTTP %s without a healthy fallback", async (status, message) => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status })));
    await expect(new HTTPIdeaService().status("card-id")).rejects.toThrow(String(message));
  });
});
