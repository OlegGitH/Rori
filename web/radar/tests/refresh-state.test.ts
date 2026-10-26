import { describe, expect, it } from "vitest";
import { sourceFreshness } from "@radar/features/radar/refresh-state";
import type { RadarRefreshState } from "@radar/types/radar";

const state = (checked: string | null, generated = "2026-10-26T12:00:00Z") => ({ generated_at: generated, last_successful_check: checked }) as unknown as RadarRefreshState;

describe("source freshness", () => {
  it("ages the last successful check against the server clock", () => {
    expect(sourceFreshness(state("2026-10-26T11:30:00Z"))).toEqual({ label: "Fresh", age: "less than an hour ago", severity: "safe" });
    expect(sourceFreshness(state("2026-10-25T09:00:00Z"))).toEqual({ label: "Aging", age: "27 hours ago", severity: "info" });
    expect(sourceFreshness(state("2026-09-28T13:10:00Z"))).toEqual({ label: "Stale", age: "27 days ago", severity: "warning" });
  });

  it("reports a missing or unreadable check as not checked", () => {
    expect(sourceFreshness(null).label).toBe("Not checked");
    expect(sourceFreshness(state(null)).label).toBe("Not checked");
    expect(sourceFreshness(state("not a date")).label).toBe("Not checked");
  });
});
