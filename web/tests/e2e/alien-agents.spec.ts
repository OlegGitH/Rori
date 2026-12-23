import { expect, test, type Page } from "./fixtures/paced";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import { sampleProject } from "./fixtures/project";
import type { AlienAgent, AlienTask } from "../../src/types/alien-agents";
import type { AlienProjectBundle, AlienProjectContent } from "../../src/types/alien-agents";
const json = (value: unknown) => ({ status: 200, contentType: "application/json", body: JSON.stringify(value) });
async function setup(page: Page, role = "admin") {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login"); await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.RORI_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click(); await expect(page).toHaveURL(/\/dashboard$/);
  const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy"; snapshot.records.projects = [sampleProject];
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  await page.route("**/api/control-plane/projects", (route) => route.fulfill(json({ projects: [sampleProject], objectives: [], runs: [] })));
  await page.route("**/api/auth/me", (route) => route.fulfill(json({ id: "owner", role, memberships: [] })));
}
const agent: AlienAgent = { id: "guest", ref: "ALN-000001", name: "Atlas Claude", provider: "anthropic", runtime: "Claude Code", model: "", project_ids: [sampleProject.id], max_concurrency: 2, status: "active", created_at: "2026-10-03T00:00:00Z" };
const task: AlienTask = { id: "task", ref: "ALT-000001", agent_id: agent.id, project_id: sampleProject.id, work_id: "", title: "Review news sources", instructions: "Inspect references without deploying.", criteria: ["Cite checked references"], collaborators: ["jarvis", "research", "critic"], operation_key: "test", status: "awaiting_review", context: { authority: "Assigned task only" }, lease_until: null, created_at: "2026-10-03T00:00:00Z", updated_at: "2026-10-03T00:00:00Z" };

test("registers a scoped guest, assigns a task and reviews the exact external handoff", async ({ page }) => {
  await setup(page); let agents: AlienAgent[] = []; let tasks: AlienTask[] = []; let reviewed = false;
  await page.route(/\/api\/control-plane\/platform\/alien-(?:agents|tasks)(?:\/|$)/, async (route) => {
    const req = route.request(), path = new URL(req.url()).pathname;
    if (path.endsWith("/review")) { expect(req.postDataJSON().report_id).toBe("report1"); reviewed = true; tasks[0] = { ...tasks[0], status: "accepted" }; return route.fulfill({ status: 204, body: "" }); }
    if (path.endsWith("/alien-tasks/task")) return route.fulfill(json({ task: tasks[0], entries: [{ id: "report1", kind: "report", actor: "alien:guest", payload: { summary: "Checked sources; report saved", tokens: 200, cost_usd: .02, tests: ["Source links checked"] }, created_at: "2026-10-03T00:01:00Z" }] }));
    if (req.method() === "POST" && path.endsWith("/alien-agents")) { agents = [{ ...agent, ...req.postDataJSON() }]; return route.fulfill({ ...json({ id: agent.id }), status: 201 }); }
    if (req.method() === "POST" && path.endsWith("/alien-tasks")) { tasks = [{ ...task, ...req.postDataJSON() }]; return route.fulfill({ ...json({ id: task.id }), status: 201 }); }
    return route.fulfill(json(path.endsWith("/alien-agents") ? agents : tasks));
  });
  await page.goto("/alien-agents"); await page.getByRole("button", { name: "Register guest" }).click();
  await page.getByLabel("Agent name").fill("Atlas Claude"); await page.getByLabel("Provider", { exact: true }).fill("anthropic"); await page.getByLabel("Runtime", { exact: true }).fill("Claude Code");
  await page.getByRole("checkbox", { name: /Atlas Website/ }).check(); await page.getByRole("button", { name: "Register agent", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Atlas Claude" })).toBeVisible(); expect(agents[0].project_ids).toEqual([sampleProject.id]);
  await page.getByRole("button", { name: "Assign work" }).click(); await page.getByLabel("Guest agent").selectOption(agent.id); await page.getByRole("combobox", { name: "Project", exact: true }).selectOption(sampleProject.id);
  await page.getByLabel("Task title").fill(task.title); await page.getByLabel("Instructions and scope").fill(task.instructions); await page.getByLabel(/Acceptance criteria/).fill(task.criteria[0]);
  await page.getByRole("checkbox", { name: "research", exact: true }).check(); await page.getByRole("button", { name: "Assign task", exact: true }).click();
  await expect(page.getByText("Checked sources; report saved")).toBeVisible(); await page.getByLabel("Review note").fill("Verified linked sources"); await page.getByRole("button", { name: "Accept handoff" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Handoff accepted" })).toBeVisible(); expect(reviewed).toBe(true);
});

test("viewer sees saved task context on mobile without guest management or review controls", async ({ page }) => {
  await setup(page, "viewer"); await page.setViewportSize({ width: 390, height: 844 });
  await page.route(/\/api\/control-plane\/platform\/alien-(?:agents|tasks)(?:\/|$)/, (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill(json(path.endsWith("/alien-agents") ? [agent] : path.endsWith("/task") ? { task, entries: [] } : [task]));
  });
  await page.goto("/alien-agents"); await page.getByRole("button", { name: /ALT-000001/ }).click();
  await expect(page.getByRole("heading", { name: "Saved context & handoff" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Register guest" })).toHaveCount(0); await expect(page.getByRole("button", { name: "Assign work" })).toHaveCount(0); await expect(page.getByRole("button", { name: "Accept handoff" })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

test("command center discovers an external assignment and opens its saved handoff", async ({ page }) => {
  await setup(page);
  await page.route(/\/api\/control-plane\/platform\/alien-(?:agents|tasks)(?:\/|$)/, (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill(json(path.endsWith("/alien-agents") ? [agent] : path.endsWith("/task") ? { task, entries: [{ id: "report1", kind: "report", actor: "alien:guest", payload: { summary: "Saved external findings" }, created_at: "2026-10-03T00:01:00Z" }] } : [task]));
  });
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "Alien Agent collaborators", exact: true })).toBeVisible();
  await expect(page.getByRole("img", { name: "Alien Agent · Atlas Claude · awaiting review", exact: true })).toBeVisible();
  await expect(page.locator('.react-flow [data-alien-marker="dashed-dot"]')).toHaveCSS("border-top-style", "dashed");
  await page.getByRole("link", { name: /ALT-000001 · Review news sources/ }).click();
  await expect(page).toHaveURL(/\/alien-agents#task=task$/);
  await expect(page.getByText("Saved external findings", { exact: true })).toBeVisible();
});

test("saves reusable project rules and transfers an interrupted task to another guest", async ({ page }) => {
  await setup(page);
  const successor = { ...agent, id: "gemini", name: "Atlas Gemini", provider: "google-gemini", runtime: "Gemini CLI" };
  let currentTask = { ...task, status: "running" as AlienTask["status"] };
  let bundle: AlienProjectBundle = { current: null, recent: [], trust: "Client-reported checkpoints are unreviewed." };
  let transferred = false;
  await page.route(/\/api\/control-plane\/platform\/alien-(?:agents|tasks|project-context)(?:\/|$)/, async (route) => {
    const req = route.request(), path = new URL(req.url()).pathname;
    if (path.includes("/alien-project-context/")) {
      if (req.method() === "POST") {
        const input = req.postDataJSON(); expect(input.base_version).toBe(0); expect(input.operation_key).toBeTruthy();
        bundle = { ...bundle, current: { id: "context1", project_id: sampleProject.id, version: 1, content: input as AlienProjectContent, actor: "user:owner", created_at: "2026-10-03T01:00:00Z" } };
        return route.fulfill({ ...json(bundle.current), status: 201 });
      }
      return route.fulfill(json(bundle));
    }
    if (path.endsWith("/handover")) {
      const input = req.postDataJSON(); expect(input.expected_agent_id).toBe(agent.id); expect(input.agent_id).toBe(successor.id);
      currentTask = { ...currentTask, agent_id: successor.id, status: "queued" }; transferred = true;
      return route.fulfill({ status: 204, body: "" });
    }
    return route.fulfill(json(path.endsWith("/alien-agents") ? [agent, successor] : path.endsWith("/task") ? { task: currentTask, entries: [{ id: "checkpoint", kind: "checkpoint", actor: "alien:guest", payload: { summary: "Parser checkpoint preserved", next_steps: "Run source tests" }, created_at: "2026-10-03T00:10:00Z" }], project_context: bundle } : [currentTask]));
  });
  await page.goto("/alien-agents"); await page.getByLabel("Context project").selectOption(sampleProject.id);
  await page.getByRole("button", { name: "Set project context" }).click();
  await page.getByLabel("Project goal", { exact: true }).fill("Finish the separate Atlas website");
  await page.getByLabel("Project rules", { exact: true }).fill("No automatic deployment. Verify source references.");
  await page.getByLabel("Setup and verification").fill("Run npm test; use vault references for credentials.");
  await page.getByRole("button", { name: "Save context revision" }).click();
  await expect(page.getByText(/Revision 1 · saved by user:owner/)).toBeVisible();
  await page.getByRole("button", { name: /ALT-000001/ }).click();
  await page.getByLabel("Successor agent").selectOption(successor.id);
  await page.getByLabel("Handover note").fill("Resume from the parser checkpoint and check sources.");
  await expect(page.getByRole("button", { name: "Transfer task" })).toBeDisabled();
  await page.getByRole("checkbox", { name: /End the previous lease/ }).check();
  await page.getByRole("button", { name: "Transfer task" }).click();
  await expect(page.getByRole("button", { name: /ALT-000001/ })).toContainText("Atlas Gemini");
  await expect(page.getByText("Parser checkpoint preserved", { exact: true })).toBeVisible();
  expect(transferred).toBe(true);
});
