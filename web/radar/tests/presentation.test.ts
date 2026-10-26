import { afterEach, describe, expect, it, vi } from "vitest";
import { safeExternalURL, sourceLabel } from "@radar/lib/presentation";
import { consequenceStory, evidenceStrength, importanceCategory } from "@radar/lib/intelligence";
import { RadarClientError, radarRead, radarWrite } from "@radar/services/browser-api";
import type { RadarEventSummary } from "@radar/types/radar";

const response = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("World Future Radar presentation boundary", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("accepts only HTTP references", () => {
    expect(safeExternalURL("https://example.com/report")).toBe("https://example.com/report");
    expect(safeExternalURL("http://example.com/report")).toBe("http://example.com/report");
    expect(safeExternalURL("javascript:alert(1)")).toBeNull();
    expect(safeExternalURL("not a URL")).toBeNull();
  });

  it("labels reference counts clearly", () => {
    expect(sourceLabel(1)).toBe("1 reference");
    expect(sourceLabel(4)).toBe("4 references");
  });

  it("turns analytical scores into understandable editorial categories", () => {
    expect(importanceCategory(96)).toBe("CRITICAL");
    expect(importanceCategory(88)).toBe("VERY HIGH");
    expect(importanceCategory(73)).toBe("HIGH");
    expect(importanceCategory(55)).toBe("MODERATE");
  });

  it("builds a certainty-labeled consequence story from a persisted event", () => {
    const event = {
      domain: "energy", title: "Data-centre demand increases", classification: "FACT", confidence: 89, source_count: 2,
      forecast: { title: "Power availability constrains growth" },
    } as RadarEventSummary;
    const story = consequenceStory(event);
    expect(story.nodes).toHaveLength(4);
    expect(story.nodes.map((node) => node.certainty)).toEqual(["observed", "analysis", "likely", "forecast"]);
    expect(story.outcome).toContain("Electricity");
    expect(evidenceStrength(event)).toBe("HIGH");
  });

  it("reads through the standalone authenticated proxy without caching", async () => {
    const fetchMock = vi.fn().mockResolvedValue(response([{ id: "event-1" }]));
    vi.stubGlobal("fetch", fetchMock);
    await expect(radarRead<Array<{ id: string }>>("/events?limit=100")).resolves.toEqual([{ id: "event-1" }]);
    expect(fetchMock).toHaveBeenCalledWith("/api/radar/events?limit=100", { cache: "no-store" });
  });

  it("surfaces API failures and rejects non-relative paths", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response({ error: "database unavailable" }, 503)));
    await expect(radarRead("/events")).rejects.toEqual(expect.objectContaining<RadarClientError>({ status: 503, message: "database unavailable" }));
    await expect(radarRead("https://example.com")).rejects.toThrow("must be relative");
  });

  it("submits an authenticated Radar refresh through the same-origin server boundary", async () => {
    const fetchMock = vi.fn().mockResolvedValue(response({ latest_refresh: { status: "completed" } }, 202));
    vi.stubGlobal("fetch", fetchMock);
    await expect(radarWrite<{ latest_refresh: { status: string } }>("/refresh")).resolves.toEqual({ latest_refresh: { status: "completed" } });
    expect(fetchMock).toHaveBeenCalledWith("/api/radar/refresh", expect.objectContaining({ method: "POST", cache: "no-store", body: "{}" }));
    await expect(radarWrite("https://example.com", {})).rejects.toThrow("must be relative");
  });
});
