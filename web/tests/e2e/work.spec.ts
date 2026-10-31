import { expect, test, type Page } from "./fixtures/paced";

async function signIn(page: Page) {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.JARVIS_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/dashboard/);
  await page.goto("/work");
}

test("guided intake persists projects, inputs, tasks and linked subtasks", async ({ page }) => {
  // This journey includes several saves plus a durable run with a bounded 60 s completion check.
  test.setTimeout(90_000);
  test.skip(process.env.JARVIS_E2E_MOCK_PROVIDER !== "true", "Mutating work intake runs only against the isolated mock-provider stack");
  await signIn(page);
  const suffix = Date.now().toString();
  const open = async (kind: string) => {
    await page.getByRole("button", { name: "Create work", exact: true }).first().click();
    await expect(page.getByRole("dialog")).toBeVisible();
    if (kind !== "Task") await page.getByRole("dialog").getByRole("button", { name: new RegExp(`^${kind}`) }).click();
  };
  const fillOutcome = async () => {
    await page.getByLabel(/^(Desired outcome|Project goal)/).fill("Compare three recovery options using supplied measurements.");
    await page.getByLabel(/^Success criteria/).fill("Compare recovery times for three options\nCite the supplied observation and identify unknowns");
    const deliverable = page.getByLabel(/^Expected deliverable/);
    if (await deliverable.isVisible()) await deliverable.fill("A comparison table and recommendation");
  };
  const save = async (kind: string) => {
    await page.getByRole("dialog").getByRole("button", { name: "Continue", exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: `Save ${kind}`, exact: true }).click();
    await expect(page.getByRole("dialog")).not.toBeVisible();
  };
  await open("Project");
  await page.getByLabel(/^Title/).fill(`Recovery project ${suffix}`);
  await fillOutcome();
  await page.getByRole("dialog").getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByLabel(/^Out of scope/).fill("No production changes");
  await save("project");
  const projectResponse = await page.request.get("/api/control-plane/projects");
  const portfolio = await projectResponse.json();
  const project = portfolio.projects.find((p: { title: string }) => p.title === `Recovery project ${suffix}`);
  expect(project.id).toBeTruthy();

  await open("Supporting input");
  await page.getByLabel(/^Title/).fill(`Recovery measurement ${suffix}`);
  await page.getByRole("dialog").getByLabel(/^Project/).selectOption(project.id);
  await page.getByLabel(/^Original source/).fill("Operator observation, local test log");
  await page.getByLabel(/^Source content/).fill("Recovery took 42 seconds in the supplied local test.");
  await page.getByRole("dialog").getByRole("button", { name: "Continue", exact: true }).click();
  await save("input");

  await open("Task");
  await page.getByLabel(/^Title/).fill(`Recovery comparison ${suffix}`);
  await page.getByRole("dialog").getByLabel(/^Project/).selectOption(project.id);
  await fillOutcome();
  await page.getByRole("dialog").getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("checkbox", { name: new RegExp(`Recovery measurement ${suffix}`) }).check();
  await save("task");
  await expect(page.getByRole("heading", { name: `Recovery comparison ${suffix}`, exact: true })).toBeVisible();
  const selectedURL = page.url();
  await page.getByText("Exact assembled brief & linked context", { exact: true }).click();
  await expect(page.locator("pre")).toContainText("42 seconds");
  await expect(page.locator("pre")).toContainText("No production changes");
  await expect(page.getByRole("button", { name: "Launch task", exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: `Recovery comparison ${suffix}`, exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Add subtask", exact: true }).click();
  await page.getByLabel(/^Title/).fill(`Verify recovery ${suffix}`);
  await expect(page.getByLabel(/^Parent task/)).not.toHaveValue("");
  await fillOutcome();
  await page.getByRole("dialog").getByRole("button", { name: "Continue", exact: true }).click();
  await save("subtask");
  await expect(page.getByText("Parent:", { exact: false }).first()).toBeVisible();

  // A credential-free full-stack test opts in explicitly. Never launch on a live provider by accident.
  if (process.env.JARVIS_E2E_MOCK_PROVIDER === "true") {
    await page.goto(selectedURL);
    await page.getByRole("button", { name: "Launch task", exact: true }).click();
    await expect(page.getByText("Mission completed", { exact: true })).toBeVisible({ timeout: 60000 });
    await page.getByRole("link", { name: /Open mission and result/ }).click();
    await expect(page.getByText("Durable result", { exact: true })).toBeVisible();
  }
});

test("popup validates required fields, protects unsaved work and fits mobile", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.getByRole("button", { name: "Create work", exact: true }).first().click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByLabel(/^Title/)).toBeFocused();
  await page.getByLabel(/^Title/).fill("Unsaved task");
  await page.keyboard.press("Escape");
  await expect(page.getByText("Discard this unsaved brief?", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Keep editing", exact: true }).click();
  await expect(page.getByLabel(/^Title/)).toHaveValue("Unsaved task");
  expect(await dialog.evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Discard changes", exact: true }).click();
  await expect(dialog).not.toBeVisible();
});
