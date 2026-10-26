import { expect, test, type Page } from "./fixtures/paced";
import { radarProject } from "./fixtures/project";
import type { BackendObjective, BackendProject } from "../../src/services/backend-types";

// Local authentication is real. Every domain mutation is intercepted and never
// creates, archives or completes a record in the owner's application database.
const original = { ...radarProject, id: "project-ui", title: "Project form fixture", status: "active" as const };
const json = (body: unknown, status = 200) => ({ status, contentType: "application/json", body: JSON.stringify(body) });
async function login(page: Page) {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const token = process.env.JARVIS_E2E_TOKEN;
  if (!token) throw new Error("JARVIS_E2E_TOKEN required");
  const origin = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  expect((await page.request.post("/api/auth/login", { headers: { Origin: origin }, data: { token } })).ok()).toBe(true);
}
function board(project: BackendProject) {
  return { project, objectives: [], work: [], runs: [], jobs: [], decisions: [], approvals: [], deviceJobs: [], usage: { orchestration: { orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [], openclaw: false, hermes: false }, totals: { input_tokens: 0, output_tokens: 0, total_tokens: 0, estimated_cost_usd: 0, unpriced_input_tokens: 0, unpriced_output_tokens: 0 }, runs: [], models: [], rate_card: "fixture", cost_note: "No provider request" } };
}
async function quickDraft(page: Page, name = "Explicitly saved project") {
  await page.getByRole("button", { name: "Quick project", exact: true }).click();
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByRole("textbox", { name: "Purpose", exact: true }).fill("Independent acceptance evidence");
  await page.getByRole("combobox", { name: "Dashboard type", exact: true }).selectOption("software_delivery");
}

test("project, edit and objective buttons persist the exact requested fields", async ({ page }) => {
  let saved: BackendProject = original;
  const projects = [saved], objectives: BackendObjective[] = [];
  let creates = 0, edits = 0, objectiveCreates = 0;
  await page.route("**/api/control-plane/projects", async route => {
    if (route.request().method() === "POST") {
      creates++; expect(route.request().postDataJSON()).toEqual({ title: "Explicitly saved project", description: "Independent acceptance evidence", project_type: "software_delivery" });
      saved = { ...original, ...route.request().postDataJSON(), id: "saved-project", ref: "PRJ-SAVED" }; projects.unshift(saved); await route.fulfill(json(saved, 201));
    } else await route.fulfill(json({ projects, objectives, runs: [] }));
  });
  await page.route("**/api/control-plane/projects/saved-project", async route => {
    edits++; expect(route.request().method()).toBe("PATCH"); expect(route.request().postDataJSON()).toEqual({ title: "Reviewed project", description: "Reviewed scope", status: "active", project_type: "research" });
    saved = { ...saved, ...route.request().postDataJSON() }; projects[0] = saved; await route.fulfill(json(saved));
  });
  await page.route("**/api/control-plane/objectives", async route => {
    objectiveCreates++; expect(route.request().postDataJSON()).toEqual({ project_id: "saved-project", title: "Release evidence", description: "Verified independently" });
    const objective: BackendObjective = { id: "saved-objective", ref: "OBJ-SAVED", project_id: "saved-project", title: "Release evidence", description: "Verified independently", status: "active", created_at: original.created_at, updated_at: original.updated_at }; objectives.push(objective); await route.fulfill(json(objective, 201));
  });
  await login(page); await page.goto("/projects"); await quickDraft(page);
  await page.getByRole("button", { name: "Create project", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Explicitly saved project", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await page.getByLabel("Name", { exact: true }).fill("Reviewed project"); await page.getByRole("textbox", { name: "Purpose", exact: true }).fill("Reviewed scope"); await page.getByRole("combobox", { name: "Dashboard type", exact: true }).selectOption("research");
  await page.getByRole("button", { name: "Save changes", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Reviewed project", exact: true })).toBeVisible();
  await page.getByLabel("Objective title", { exact: true }).fill("Release evidence"); await page.getByLabel("Definition of done", { exact: true }).fill("Verified independently");
  await page.getByRole("button", { name: "Add", exact: true }).click(); await expect(page.getByText("Release evidence", { exact: true })).toBeVisible();
  expect(creates).toBe(1); expect(edits).toBe(1); expect(objectiveCreates).toBe(1);
  await page.reload(); await expect(page.getByRole("heading", { name: "Reviewed project", exact: true })).toBeVisible(); await expect(page.getByText("Release evidence", { exact: true })).toBeVisible();
});

test("failed project saves preserve input and never invent successful creation", async ({ page }) => {
  await page.route("**/api/control-plane/projects", route => route.fulfill(route.request().method() === "POST" ? json({ error: "Project changes denied by policy" }, 403) : json({ projects: [original], objectives: [], runs: [] })));
  await login(page); await page.goto("/projects"); await quickDraft(page);
  await page.getByRole("button", { name: "Create project", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Project changes denied by policy" })).toBeVisible();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Explicitly saved project");
  await expect(page.getByRole("heading", { name: "Explicitly saved project", exact: true })).toHaveCount(0);
});

test("a delayed portfolio response cannot erase a newly saved project", async ({ page }) => {
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/control-plane/projects", async route => {
    if (route.request().method() === "POST") await route.fulfill(json({ ...original, ...route.request().postDataJSON(), id: "created-during-load" }, 201));
    else { await pending; await route.fulfill(json({ projects: [original], objectives: [], runs: [] })); }
  });
  await login(page); await page.goto("/projects"); await quickDraft(page);
  await page.getByRole("button", { name: "Create project", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Explicitly saved project", exact: true })).toBeVisible();
  const delivered = page.waitForResponse(response => response.url().endsWith("/api/control-plane/projects") && response.request().method() === "GET"); release(); await delivered;
  await expect(page.getByRole("heading", { name: "Explicitly saved project", exact: true })).toBeVisible();
});

test("a mismatched board response is rejected instead of displaying another project", async ({ page }) => {
  await page.route("**/api/control-plane/project-board/project-ui", route => route.fulfill(json(board({ ...original, id: "wrong-project", title: "Wrong project must stay hidden" }))));
  await login(page); await page.goto("/projects/project-ui");
  await expect(page.getByRole("alert").filter({ hasText: "Project board response does not match" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Wrong project must stay hidden", exact: true })).toHaveCount(0);
});

test("a newer board poll survives an older initial response", async ({ page }) => {
  let release!: () => void, reads = 0;
  const old = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/control-plane/project-board/project-ui", async route => {
    reads++;
    if (reads === 1) { await old; await route.fulfill(json(board(original))); }
    else await route.fulfill(json(board({ ...original, title: "Latest project observation" })));
  });
  await login(page); await page.goto("/projects/project-ui");
  await expect(page.getByRole("heading", { name: "Latest project observation", exact: true })).toBeVisible({ timeout: 15000 });
  const delivered = page.waitForResponse(response => response.url().endsWith("/api/control-plane/project-board/project-ui")); release(); await delivered;
  await expect(page.getByRole("heading", { name: "Latest project observation", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Project form fixture", exact: true })).toHaveCount(0);
});


test("long saved project context and filters stay usable at390 pixels", async ({ page }) => {
  const project = { ...original, description: "source-record://".repeat(400) };
  await page.route("**/api/control-plane/projects", route => route.fulfill(json({ projects: [project], objectives: [], runs: [] })));
  await page.setViewportSize({ width: 390, height: 844 });
  await login(page); await page.goto("/projects");
  await expect(page.getByRole("heading", { name: original.title, exact: true })).toBeVisible();
  await page.getByLabel("Filter by project type").scrollIntoViewIfNeeded();
  await expect(page.getByLabel("Filter by project type")).toBeInViewport();
  await expect(page.getByLabel("Filter by project status")).toBeInViewport();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
  await page.getByRole("button", { name: "Quick project", exact: true }).click();
  await expect(page.getByLabel("Name", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
});
