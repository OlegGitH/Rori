import { expect, test, type Page } from "./fixtures/paced";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import { emptyBrief, type WorkRecord } from "../../src/types/work";
import { radarProject } from "./fixtures/project";
import type { AuthUser } from "../../src/lib/auth";

test.use({ video: "off" });

const json = (value: unknown, status = 200) => ({ status, contentType: "application/json", body: JSON.stringify(value) });
const brief: WorkRecord = { id: "task-planned", ref: "WRK-MOBILE", kind: "task", title: "Check Radar sources", project_id: radarProject.id, parent_id: null, brief: { ...emptyBrief(), outcome: "Verify source references", criteria: ["List checked sources"], deliverable: "Source report" }, prompt: "Verify source references. Do not deploy or change authority.", created_by: "owner", created_at: "2026-10-04T00:00:00Z", run_id: null, status: "planned" };

async function setup(page: Page, options: { role?: AuthUser["role"]; permissions?: string[]; stale?: boolean; memberships?: boolean } = {}) {
  // Browser-only fixture: never creates records or performs actions in the operator's DB.
  const base = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  await page.context().addCookies([{ name: "jarvis_access", value: "mobile-ui-fixture-only", url: base, httpOnly: true, sameSite: "Strict" }]);
  await page.addInitScript(() => { localStorage.setItem("jarvis:onboarding:v1", "complete"); localStorage.removeItem("jarvis:project-scope"); });
  const role = options.role ?? "admin";
  const user: AuthUser = { id: "owner", name: "Mobile reviewer", email: "", role, status: "active", created_at: brief.created_at, organization_id: "one", active_organization_id: "one", auth_method: "test", permissions: options.permissions ?? (role === "viewer" ? ["read"] : role === "operator" ? ["read", "write"] : ["read", "write", "admin"]), memberships: options.memberships ? ["one", "two"].map((id) => ({ organization_id: id, role, organization: { id, external_id: `org_${id}`, name: `Organization ${id}`, slug: id, status: "active" } })) : [] };
  const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy";
  snapshot.records.projects = [radarProject, { ...radarProject, id: "fly", ref: "PRJ-FLY", title: "Fly-Brain NeuroAI", description: "Independent application", application_url: "javascript:alert(1)" }];
  snapshot.records.runs = [{ id: "run-active", project_id: radarProject.id, status: "running", message: "Investigate latest sources", session_id: "session", objective_id: null, answer: "", error: "", workflow_id: "run-active", model: "fixture-model", created_at: brief.created_at }];
  snapshot.approvals = [{ id: "APR-MOBILE", recordId: "approval-saved", agent: "jarvis", mission: "Device control", action: "command.run", reason: "Run the reviewed project tests", target: "device:computer", risk: 72, blastRadius: "Approved workspace only", sensitivity: "internal", impact: "Execute command", reversible: false, confidence: 0, evidence: 0, status: "pending", proposalHash: "frozen-proposal-sha256", projectId: radarProject.id, proposal: { device_id: "computer", action: "command.run", input: { command: "go", args: ["test", "./..."], workspace: "radar" } } }];
  snapshot.projectUsage = [{ project_id: radarProject.id, project_ref: radarProject.ref, project_title: radarProject.title, input_tokens: 70_000, output_tokens: 1923, total_tokens: 71_923, estimated_cost_usd: .2449, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: ["JarvisRunV3"] }];
  snapshot.devices = [{ id: "computer", ref: "DEV-MOBILE", name: "Review Mac", hostname: "test-host", platform: "darwin", version: "0.2", status: "active", capabilities: ["workspace.read"], key_fingerprint: "fixture", task_queue: "", connection_mode: "https_pull", last_seen_at: new Date().toISOString(), last_transfer_at: null, bytes_to_device: 0, bytes_from_device: 0, created_at: brief.created_at, updated_at: brief.created_at }];
  let records = [brief]; let outage = false;
  await page.route("**/api/auth/me", (route) => route.fulfill(json(user)));
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(outage ? json({ error: "Backend interrupted" }, 503) : json({ ...snapshot, fetchedAt: new Date(Date.now() - (options.stale ? 60_000 : 0)).toISOString() })));
  await page.route("**/api/control-plane/readiness", (route) => route.fulfill(json({ status: "ready", checks: [], generated_at: new Date().toISOString() })));
  await page.route("**/api/control-plane/projects", (route) => route.fulfill(json({ projects: snapshot.records.projects, objectives: [], runs: snapshot.records.runs })));
  await page.route(/\/api\/control-plane\/work(?:\?|$)/, (route) => {
    if (route.request().method() === "POST") { const input = route.request().postDataJSON(); records = [{ ...brief, ...input, id: "task-new", title: input.title }, ...records]; return route.fulfill(json(records[0], 201)); }
    return route.fulfill(json(records));
  });
  return { snapshot, user, failSnapshot: () => { outage = true; } };
}

for (const width of [320, 390, 768]) {
  test(`phone workspace is readable and navigable at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 }); await setup(page); await page.goto("/mobile");
    await expect(page.getByRole("heading", { name: "Your command center" })).toBeVisible();
    await expect(page.getByText("Connected to your control plane", { exact: true })).toBeVisible();
    await expect(page.getByRole("region", { name: "Mobile summary" })).toContainText("71,923");
    await expect(page.getByText("$0.2449", { exact: true })).toBeVisible();
    const nav = page.getByRole("navigation", { name: "Mobile navigation" });
    await nav.getByRole("link", { name: "Projects", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Your projects" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "World Future Radar" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    expect(await nav.evaluate((node) => node.getBoundingClientRect().bottom <= window.innerHeight)).toBe(true);
    await page.getByLabel("Mobile project scope").selectOption(radarProject.id);
    await expect(page.getByRole("heading", { name: "Fly-Brain NeuroAI" })).toHaveCount(0);
    await nav.getByRole("link", { name: "Home", exact: true }).click();
    await expect(page.getByLabel("Mobile project scope")).toHaveValue(radarProject.id);
  });
}

test("approval requires full payload review and an explicit exact-record confirmation", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 }); const { snapshot } = await setup(page); let requests = 0;
  await page.route("**/api/control-plane/approvals/approval-saved/approve", (route) => { requests++; snapshot.approvals = []; return route.fulfill(json({ status: "approved" })); });
  await page.goto("/mobile/approvals"); await page.getByRole("button", { name: "Review approval" }).click();
  const dialog = page.getByRole("dialog", { name: "Approve this exact action?" });
  await expect(dialog.getByLabel("Exact proposed payload")).toContainText('"workspace": "radar"');
  await expect(dialog).toContainText("frozen-proposal-sha256"); expect(requests).toBe(0);
  await dialog.getByRole("button", { name: "Go back" }).click(); expect(requests).toBe(0);
  await page.getByRole("button", { name: "Review approval" }).click();
  await dialog.getByRole("button", { name: "Confirm approval" }).click();
  await expect(page.getByText("Approval saved. The exact proposed action may now execute.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No pending approvals" })).toBeVisible(); expect(requests).toBe(1);
});

test("a conflicting approval remains inspectable without a false success message", async ({ page }) => {
  await setup(page); await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/control-plane/approvals/approval-saved/approve", (route) => route.fulfill(json({ error: "Another operator already decided this proposal" }, 409)));
  await page.goto("/mobile/approvals"); await page.getByRole("button", { name: "Review approval" }).click();
  await page.getByRole("button", { name: "Confirm approval" }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("Another operator already decided");
  await expect(page.getByText("Approval saved. The exact proposed action may now execute.")).toHaveCount(0);
});

test("offline and interrupted backend states retain records and disable phone mutations", async ({ page }) => {
  await setup(page); await page.setViewportSize({ width: 390, height: 844 }); await page.goto("/mobile/approvals");
  await expect(page.getByRole("button", { name: "Review approval" })).toBeEnabled();
  await page.context().setOffline(true);
  await expect(page.getByText("You are offline", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Review approval" })).toBeDisabled();
  await expect(page.getByText("command.run", { exact: true })).toBeVisible();
  await page.context().setOffline(false);
});

test("stale data and write-scoped viewer identities cannot grant authority", async ({ page }) => {
  await setup(page, { stale: true }); await page.goto("/mobile/approvals");
  await expect(page.getByText("Connection needs a refresh", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Review approval" })).toBeDisabled();
  await page.unrouteAll({ behavior: "wait" }); await setup(page, { role: "viewer", permissions: ["read", "write"] }); await page.goto("/mobile/work");
  await expect(page.getByText("Read-only access · viewer.", { exact: false })).toBeVisible();
  await expect(page.getByRole("button", { name: "Launch", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "New work", exact: true })).toHaveCount(0);
});

test("cancellation is confirmed and described as a request, not instant termination", async ({ page }) => {
  const { snapshot, failSnapshot } = await setup(page); let cancellations = 0;
  await page.route("**/api/control-plane/runs/run-active/cancel", (route) => { cancellations++; snapshot.records.runs[0].status = "cancel_requested"; return route.fulfill(json({ status: "cancel_requested" })); });
  await page.goto("/mobile"); await page.getByRole("button", { name: "Cancel run", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Cancel this run?" })).toContainText("an action already executing may finish"); expect(cancellations).toBe(0);
  await page.getByRole("button", { name: "Confirm cancellation" }).click();
  await expect(page.getByText(/Cancellation requested. Work stops at its next checkpoint/)).toBeVisible(); expect(cancellations).toBe(1);
  failSnapshot(); await page.getByRole("button", { name: "Refresh mobile data" }).click();
  await expect(page.getByText("Connection needs a refresh", { exact: true })).toBeVisible();
});

test("saved task launch reviews the frozen brief and submits only after confirmation", async ({ page }) => {
  await setup(page); let launches = 0;
  await page.route("**/api/control-plane/work/task-planned/launch", (route) => { launches++; return route.fulfill(json({ id: "run-launched", session_id: "session", status: "queued", workflow_id: "run-launched" })); });
  await page.goto("/mobile/work"); await page.getByRole("button", { name: "Launch", exact: true }).click();
  await expect(page.getByLabel("Frozen task brief")).toContainText("Do not deploy or change authority"); expect(launches).toBe(0);
  await page.getByRole("button", { name: "Confirm launch" }).click();
  await expect(page).toHaveURL(/\/missions\?run=run-launched$/); expect(launches).toBe(1);
});

test("operators cannot administer devices; administrators confirm suspension", async ({ page }) => {
  await setup(page, { role: "operator" }); await page.goto("/mobile/devices");
  await expect(page.getByRole("button", { name: "Suspend", exact: true })).toBeDisabled();
  await page.unrouteAll({ behavior: "wait" }); const { snapshot } = await setup(page); let updates = 0;
  await page.route("**/api/control-plane/devices/computer", (route) => { expect(route.request().postDataJSON()).toEqual({ status: "suspended" }); updates++; snapshot.devices[0].status = "suspended"; return route.fulfill(json({ status: "suspended" })); });
  await page.goto("/mobile/devices"); await page.getByRole("button", { name: "Suspend", exact: true }).click(); expect(updates).toBe(0);
  await page.getByRole("button", { name: "Confirm device change" }).click();
  await expect(page.getByRole("button", { name: "Reactivate", exact: true })).toBeVisible(); expect(updates).toBe(1);
});

test("More reaches full controls and organization switching with keyboard-safe dismissal", async ({ page }) => {
  await setup(page, { memberships: true }); await page.setViewportSize({ width: 390, height: 844 }); await page.goto("/mobile");
  await page.getByRole("button", { name: "More controls" }).click();
  const drawer = page.getByRole("dialog", { name: "All controls" });
  await expect(drawer.getByLabel("Mobile organization")).toBeVisible();
  await expect(drawer.getByRole("navigation", { name: "Control plane modules" })).toBeVisible();
  await page.keyboard.press("Escape"); await expect(drawer).toHaveCount(0);
  await expect(page.getByRole("button", { name: "More controls" })).toBeFocused();
  await page.getByRole("button", { name: "Install", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Add Rori to your phone" })).toContainText("Share → Add to Home Screen");
  await page.getByRole("button", { name: "Close installation guide" }).click();
});

test("manifest and icons are public while the mobile workspace still requires sign-in", async ({ page, request }) => {
  const response = await request.get("/manifest.webmanifest"); expect(response.ok()).toBe(true);
  const manifest = await response.json(); expect(manifest.start_url).toBe("/mobile");
  for (const icon of manifest.icons) expect((await request.get(icon.src)).ok()).toBe(true);
  await page.goto("/mobile"); await expect(page).toHaveURL(/\/login\?returnTo=%2Fmobile$/);
});

test("phone intake saves a scoped task without implicitly starting work", async ({ page }) => {
  await setup(page); await page.setViewportSize({ width: 390, height: 844 }); let launches = 0;
  await page.route("**/api/control-plane/work/*/launch", (route) => { launches++; return route.fulfill(json({ error: "No launch is expected" }, 400)); });
  await page.goto("/mobile/work"); await page.getByLabel("Mobile project scope").selectOption(radarProject.id);
  await page.getByRole("button", { name: "New work", exact: true }).click(); const dialog = page.getByRole("dialog", { name: "Create task", exact: true });
  await dialog.getByLabel("Title *", { exact: false }).fill("Mobile source review");
  await dialog.getByLabel("Desired outcome *", { exact: false }).fill("Check the newest source references");
  await dialog.getByLabel("Success criteria *", { exact: false }).fill("Identify every checked source");
  await dialog.getByLabel("Expected deliverable *", { exact: false }).fill("A source review report");
  await dialog.getByRole("button", { name: "Continue", exact: true }).click();
  await dialog.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(dialog).toContainText("World Future Radar");
  await dialog.getByRole("button", { name: "Save task", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Mobile source review", exact: true })).toBeVisible(); expect(launches).toBe(0);
});

test("denial is explicit and proposals missing exact payloads cannot be approved", async ({ page }) => {
  const { snapshot } = await setup(page); let denials = 0;
  await page.route("**/api/control-plane/approvals/approval-saved/deny", (route) => { denials++; snapshot.approvals = []; return route.fulfill(json({ status: "denied" })); });
  await page.goto("/mobile/approvals"); await page.getByRole("button", { name: "Review denial" }).click(); expect(denials).toBe(0);
  await page.getByRole("button", { name: "Confirm denial" }).click();
  await expect(page.getByText("Denial saved. This proposal cannot execute.")).toBeVisible(); expect(denials).toBe(1);
  snapshot.approvals = [{ id: "missing", recordId: "missing", status: "pending", proposalHash: "hash" }] as never;
  await page.getByRole("button", { name: "Refresh mobile data" }).click();
  await expect(page.getByRole("button", { name: "Review approval" })).toBeDisabled();
});
