import { expect, test, type Page } from "./fixtures/paced";
import { AUTH_COOKIE } from "../../src/lib/auth";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import type { WorkingRules, WorkingRulesInput } from "../../src/types/platform";

// Browser interaction tests use explicit authenticated UI fixtures. Real
// permission checks and persistence are covered by Go API/RLS tests.
const json = (body: unknown, status = 200) => ({ status, contentType: "application/json", body: JSON.stringify(body) });
async function setup(page: Page, role = "admin") {
  const origin = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  await page.context().addCookies([{ name: AUTH_COOKIE, value: "working-rules-ui-fixture", url: origin, httpOnly: true }]);
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy";
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  await page.route("**/api/control-plane/readiness", (route) => route.fulfill(json({ checks: [], status: "unknown" })));
  await page.route("**/api/auth/me", (route) => route.fulfill(json({ id: "owner", name: "Fixture owner", role, memberships: [] })));
  await page.route("**/api/control-plane/platform/settings", (route) => route.fulfill(json({ device_reads: true, device_commands: true, max_jobs: 12, max_manager_rounds: 8, max_specialist_turns: 8, firewall_mode: "flag", egress_enforced: false, updated_at: "2026-10-11T00:00:00Z", updated_by: "system" })));
}
const initial: WorkingRules = { id: "", version: 0, content: { rules: "", bump_version: false, verify_deployment: false }, actor: "", created_at: "" };

test("administrator saves release rules and retrieves them after reload", async ({ page }) => {
  await setup(page); let saved = initial; let input: WorkingRulesInput | null = null;
  await page.route("**/api/control-plane/platform/settings/working-rules", (route) => {
    if (route.request().method() === "PUT") {
      input = route.request().postDataJSON();
      const content = { rules: input!.rules, bump_version: input!.bump_version, verify_deployment: input!.verify_deployment };
      saved = { id: "revision-1", version: 1, content, actor: "user:owner", created_at: "2026-10-11T00:00:00Z" };
    }
    return route.fulfill(json(saved));
  });
  const errors: string[] = []; page.on("pageerror", (error) => errors.push(error.message));
  await page.goto("/settings"); await page.getByRole("button", { name: "Set working rules", exact: true }).click();
  await page.getByRole("button", { name: "Use release checklist" }).click();
  await expect(page.getByLabel("Standing instructions")).toContainText("Keep each project a separate application");
  await page.getByRole("button", { name: "Save working rules", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Working rules saved" })).toBeVisible();
  expect(input).toMatchObject({ base_version: 0, bump_version: true, verify_deployment: true });
  expect((input as unknown as WorkingRulesInput).operation_key).toBeTruthy();
  await page.reload(); await expect(page.getByText(/Revision 1/)).toBeVisible();
  await expect(page.getByText("Version bump: Required in agent instructions")).toBeVisible();
  expect(errors).toEqual([]);
});

test("a conflicting save keeps the draft until the administrator reloads", async ({ page }) => {
  await setup(page);
  await page.route("**/api/control-plane/platform/settings/working-rules", (route) => route.fulfill(route.request().method() === "PUT" ? json({ error: "Working rules changed; reload before editing" }, 409) : json(initial)));
  await page.goto("/settings"); await page.getByRole("button", { name: "Set working rules", exact: true }).click();
  await page.getByLabel("Standing instructions").fill("Do not conceal failed deployments.");
  await page.getByRole("button", { name: "Save working rules", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Working rules changed" })).toBeVisible();
  await expect(page.getByLabel("Standing instructions")).toHaveValue("Do not conceal failed deployments.");
  await page.getByRole("button", { name: "Cancel / reload" }).click();
  await expect(page.getByLabel("Standing instructions")).toHaveCount(0);
});

test("viewer can read rules on mobile without editing them", async ({ page }) => {
  await setup(page, "viewer"); await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/control-plane/platform/settings/working-rules", (route) => route.fulfill(json({ ...initial, id: "rule", version: 1, content: { ...initial.content, rules: "Run tests before a release." } })));
  await page.goto("/settings"); await expect(page.getByText("Run tests before a release.", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /Set working rules|Edit working rules|Save working rules/ })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
