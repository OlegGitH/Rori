import { describe, expect, it } from "vitest";
import { allNavPages, canSee, locate, navigation, retiredRoute, retiredRoutes } from "@/config/navigation";
import { moduleStatusForPath, moduleStatusRegistry, normalizeModulePath } from "@/config/module-status";

describe("module truth registry", () => {
  it("classifies every page reachable from the sidebar explicitly", () => {
    const missing = allNavPages.map((page) => normalizeModulePath(page.href)).filter((path) => !moduleStatusRegistry[path]);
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

describe("navigation", () => {
  it("keeps the sidebar short and every page in exactly one place", () => {
    const entries = navigation.flatMap((group) => group.items);
    expect(navigation).toHaveLength(5);
    expect(entries.length).toBeLessThanOrEqual(20);
    const hrefs = allNavPages.map((page) => page.href);
    expect(new Set(hrefs).size).toBe(hrefs.length);
    for (const item of entries) if (item.tabs) expect(item.tabs[0].href).toBe(item.href);
  });

  it("redirects retired pages to a page that is still listed", () => {
    for (const [path, target] of Object.entries(retiredRoutes)) {
      expect(allNavPages.some((page) => page.href === `/${path}`)).toBe(false);
      expect(moduleStatusRegistry[path]).toBeUndefined();
      expect(allNavPages.some((page) => page.href === target)).toBe(true);
      expect(retiredRoute(path)).toBe(target);
    }
  });

  it("does not treat built-in object names as retired routes", () => {
    for (const path of ["constructor", "toString", "hasOwnProperty", "__proto__"]) expect(retiredRoute(path)).toBeUndefined();
  });

  it.each([
    ["/security/threats", "Security", "Threats"],
    ["/security", "Security", "Overview"],
    ["/settings/vault", "Settings", "Credential vault"],
    ["/agents/agt-1", "Agents", "Fleet"],
    ["/projects/PRJ-1", "Projects", "Projects"],
    ["/docs/mobile-control", "Docs", "Documentation"],
    ["/activity", "Notifications", "Event timeline"],
  ])("places %s under %s → %s", (path, area, tab) => {
    expect(locate(path)).toMatchObject({ item: { label: area }, tab: { label: tab } });
  });

  it("does not claim unrelated prefixes or unlisted pages", () => {
    expect(locate("/settingsx")).toBeNull();
    expect(locate("/mobile")).toBeNull();
  });

  it("shows administrator pages only to the roles that can use them", () => {
    expect(canSee(undefined, null)).toBe(true);
    expect(canSee("admin", null)).toBe(false);
    expect(canSee("admin", { role: "operator" })).toBe(false);
    expect(canSee("admin", { role: "admin" })).toBe(true);
    expect(canSee("platform", { role: "admin" })).toBe(false);
    expect(canSee("platform", { role: "viewer", platform: true })).toBe(true);
  });
});
