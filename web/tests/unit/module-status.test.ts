import { describe, expect, it } from "vitest";
import { allNavItems } from "@/config/navigation";
import { moduleStatusForPath, moduleStatusRegistry, normalizeModulePath } from "@/config/module-status";

describe("module truth registry", () => {
  it("classifies every visible navigation route explicitly", () => {
    const missing = allNavItems.map((item) => normalizeModulePath(item.href)).filter((path) => !moduleStatusRegistry[path]);
    expect(missing).toEqual([]);
  });

  it("keeps non-operational modules detached from enforcement claims", () => {
    for (const record of Object.values(moduleStatusRegistry)) {
      if (record.status === "demonstration" || record.status === "planned") {
        expect(record.enforcement).toBe("No enforcement API");
      }
    }
  });

  it("normalizes record detail pages without trusting arbitrary paths", () => {
    expect(moduleStatusForPath("/agents/agt-123").path).toBe("agents/[agentId]");
    expect(moduleStatusForPath("projects/PRJ-003").path).toBe("projects/[projectId]");
    expect(moduleStatusForPath("unknown/module").status).toBe("planned");
  });
});
