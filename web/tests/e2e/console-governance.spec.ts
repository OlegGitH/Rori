import { expect, test, type Page } from "./fixtures/paced";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import type { ControlPlaneSnapshot } from "../../src/types/control-plane";
const json = (body: unknown, status = 200) => ({ status, contentType: "application/json", body: JSON.stringify(body) });
const now = "2026-10-24T12:00:00Z";
async function start(page: Page, snapshot = emptyControlPlaneSnapshot()) {
  snapshot.backendStatus = "healthy";
  // Fail closed if a test forgets to intercept any execution/security mutation.
  await page.route("**/api/control-plane/**", route => route.request().method() === "GET" ? route.continue() : route.fulfill(json({ error: "Unexpected fixture mutation" }, 403)));
  await page.route("**/api/control-plane/snapshot", route => route.fulfill(json(snapshot)));
  await page.route("**/api/control-plane/readiness", route => route.fulfill(json({ status: "ready", generated_at: now, checks: [{ key: "providers", label: "Providers", status: "ok", detail: "Test fixture only; no provider call" }] })));
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const origin = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  expect((await page.request.post("/api/auth/login", { headers: { Origin: origin }, data: { token: process.env.JARVIS_E2E_TOKEN } })).ok()).toBe(true);
}
function proposalSnapshot(): ControlPlaneSnapshot {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.records.decisions = [{ id: "proposal-fixture", ref: "ADR-FIXTURE", project_id: "project", run_id: null, title: "Review proposal", recommendation: "Use saved evidence", rationale: "Review independently", status: "proposed", supersedes_id: null, accepted_at: null, created_at: now, updated_at: now, evidence_ids: [], result_ids: [] }];
  snapshot.certificates = [{ id: "ADR-FIXTURE", recordId: "proposal-fixture", status: "proposed", action: "Use saved evidence", agent: "Operator", mission: "Fixture", confidence: 0, risk: 0, blastRadius: "", policy: "", approval: "", result: "", hash: "fixture", timestamp: now }];
  return snapshot;
}

test("decision form submits only a proposal and never auto-adopts it", async ({ page }) => {
  await start(page); let proposals = 0, adoptions = 0;
  await page.route("**/api/control-plane/decisions", async route => { proposals++; expect(route.request().method()).toBe("POST"); expect(route.request().postDataJSON()).toMatchObject({ title: "Reviewed release", recommendation: "Use artifact A", rationale: "Verified by independent tests" }); await route.fulfill(json({ id: "proposal-fixture" }, 201)); });
  await page.route("**/api/control-plane/decisions/*/accept", route => { adoptions++; return route.fulfill(json({})); });
  await page.goto("/decisions"); await page.getByRole("button", { name: "Propose decision" }).click();
  await page.getByRole("textbox", { name: "Title", exact: true }).fill("Reviewed release"); await page.getByRole("textbox", { name: "Recommendation", exact: true }).fill("Use artifact A"); await page.getByRole("textbox", { name: "Rationale", exact: true }).fill("Verified by independent tests");
  await page.getByRole("button", { name: "Save proposal", exact: true }).click(); await expect(page.getByText("New decision proposal", { exact: true })).toHaveCount(0); expect(proposals).toBe(1); expect(adoptions).toBe(0);
});

test("decision controls lock during a request and a denied adoption stays proposed", async ({ page }) => {
  await start(page, proposalSnapshot()); let release!: () => void, accepts = 0;
  const pending = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/control-plane/decisions/proposal-fixture/accept", async route => { accepts++; await pending; await route.fulfill(json({ error: "Adoption denied by organization policy" }, 403)); });
  await page.goto("/decisions"); await page.getByRole("button", { name: "Accept decision", exact: true }).click(); await expect(page.getByRole("button", { name: "Reject decision", exact: true })).toBeDisabled();
  release(); await expect(page.getByRole("alert").filter({ hasText: "Adoption denied by organization policy" })).toBeVisible(); await expect(page.getByRole("button", { name: "Accept decision", exact: true })).toBeEnabled(); await expect(page.getByText("proposed", { exact: true })).toBeVisible(); expect(accepts).toBe(1);
});

test("memory firewall shows denied interception reads", async ({ page }) => {
  await start(page);
  await page.route("**/api/control-plane/platform/settings", route => route.fulfill(json({ device_reads: true, device_commands: false, max_jobs: 12, max_manager_rounds: 8, max_specialist_turns: 8, firewall_mode: "flag", egress_enforced: true, updated_by: "fixture", updated_at: now })));
  await page.route("**/api/control-plane/platform/findings?*", route => route.fulfill(json({ error: "Interception records denied" }, 403)));
  await page.goto("/security/memory"); await expect(page.getByRole("alert").filter({ hasText: "Interception records denied" })).toBeVisible();
});

test("launch button submits the exact mission without executing a real run", async ({ page }) => {
  await start(page); let launches = 0;
  await page.route("**/api/control-plane/projects", route => route.fulfill(json({ projects: [], objectives: [], runs: [] })));
  await page.route("**/api/control-plane/missions", route => { launches++; expect(route.request().postDataJSON()).toEqual({ title: "Controlled investigation", message: "Inspect saved evidence", project_id: "", objective_id: "" }); return route.fulfill(json({ id: "fixture-run", session_id: "fixture-session", status: "queued", workflow_id: "fixture-workflow" }, 202)); });
  await page.goto("/missions"); await page.getByRole("button", { name: "Run now", exact: true }).click(); await page.getByRole("textbox", { name: "Mission title", exact: true }).fill("Controlled investigation"); await page.getByRole("textbox", { name: "Mission brief", exact: true }).fill("Inspect saved evidence"); await page.getByRole("button", { name: "Launch mission", exact: true }).click(); await expect(page.getByText("Launch a durable mission", { exact: true })).toHaveCount(0); expect(launches).toBe(1);
});

test("project read failures remain visible on mission intake", async ({ page }) => {
  await start(page); await page.route("**/api/control-plane/projects", route => route.fulfill(json({ error: "Mission project inventory denied" }, 403)));
  await page.goto("/missions?launch=1"); await expect(page.getByRole("alert").filter({ hasText: "Mission project inventory denied" })).toBeVisible();
});

test("budget drafts never carry into a different selected mission", async ({ page }) => {
  const snapshot = emptyControlPlaneSnapshot(); snapshot.missions = ["one", "two"].map(id => ({ id, name: `Mission ${id}`, status: "running", owner: "fixture", coordinator: "Rori", agents: 0, completion: 0, risk: 0, tokens: "0", runtime: "fixture" }));
  await start(page, snapshot); await page.goto("/missions"); await page.getByRole("textbox", { name: "New run limit in USD", exact: true }).fill("500"); await page.getByRole("button", { name: /Mission two/ }).click(); await expect(page.getByRole("textbox", { name: "New run limit in USD", exact: true })).toHaveValue("");
});
