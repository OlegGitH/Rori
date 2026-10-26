import { expect, test, type Page } from "./fixtures/paced";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import { radarProject } from "./fixtures/project";
import { newScanConfig } from "../../src/features/project-scans/scan-config";
import type { ProjectScanAgent } from "../../src/types/project-scans";

const json = (value: unknown) => ({ status: 200, contentType: "application/json", body: JSON.stringify(value) });
async function setup(page: Page, role = "admin") {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.JARVIS_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  snapshot.records.projects = [radarProject];
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  await page.route("**/api/control-plane/projects", (route) => route.fulfill(json({ projects: [radarProject], objectives: [], runs: [] })));
  await page.route("**/api/auth/me", (route) => route.fulfill(json({ id: "owner", role, memberships: [] })));
}

test("creates a watcher with an explicit project selection and requests a scan", async ({ page }) => {
  await setup(page);
  let agents: ProjectScanAgent[] = [];
  let queued = false;
  await page.route(/\/api\/control-plane\/platform\/project-scans(?:\/|\?|$)/, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/reports")) return route.fulfill(json([]));
    if (path.endsWith("/scan")) { queued = true; return route.fulfill({ ...json({ status: "queued" }), status: 202 }); }
    if (request.method() === "POST") {
      agents = [{ ...request.postDataJSON(), id: "scan-e2e", status: "paused", next_scan_at: "2026-10-02T00:00:00Z", requested_at: null, lease_until: null, last_scanned_at: null, last_error: "" }];
      return route.fulfill({ ...json({ id: "scan-e2e" }), status: 201 });
    }
    return route.fulfill(json(agents));
  });
  await page.goto("/project-scans");
  await page.getByRole("button", { name: "Add agent" }).first().click();
  await expect(page.getByRole("button", { name: "Save agent" })).toBeDisabled();
  await page.getByLabel("Agent name").fill("Radar task watcher");
  await page.getByRole("checkbox", { name: /World Future Radar/ }).check();
  await page.getByRole("button", { name: "Save agent" }).click();
  await expect(page.getByRole("heading", { name: "Radar task watcher" })).toBeVisible();
  expect(agents[0].project_ids).toEqual([radarProject.id]);
  expect(agents[0].enabled).toBe(false);
  await page.getByRole("button", { name: "Scan now" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Scan queued" })).toBeVisible();
  expect(queued).toBe(true);
});

test("viewer can read reports but cannot change watchers or request scans on mobile", async ({ page }) => {
  await setup(page, "viewer");
  await page.setViewportSize({ width: 390, height: 844 });
  const agent: ProjectScanAgent = { ...newScanConfig(), project_ids: [radarProject.id], id: "s1", status: "paused", next_scan_at: "2026-10-02T00:00:00Z", requested_at: null, lease_until: null, last_scanned_at: null, last_error: "" };
  await page.route(/\/api\/control-plane\/platform\/project-scans(?:\/|\?|$)/, (route) => route.fulfill(json(route.request().url().includes("/reports") ? [] : [agent])));
  await page.goto("/project-scans");
  await expect(page.getByRole("button", { name: "Scan now" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Configure", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Add agent" }).first()).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
