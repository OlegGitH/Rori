import { expect, test, type Page } from "./fixtures/paced";

const token = process.env.JARVIS_E2E_TOKEN;

async function signIn(page: Page) {
  if (!token) throw new Error("JARVIS_E2E_TOKEN is required");
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(token);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  const skip = page.getByRole("button", { name: "Skip tour" });
  if (await skip.isVisible().catch(() => false)) await skip.click();
}

test("shows the persisted epistemic records and honest implementation boundary", async ({ page }) => {
  await signIn(page);
  await page.goto("/epistemic");

  await expect(page.getByRole("heading", { name: "Epistemic Engine", exact: true })).toBeVisible();
  for (const metric of ["Evidence records", "Supplied material", "Unverified model knowledge", "Specialist results", "Accepted decisions", "Decision linkage"]) {
    await expect(page.getByText(metric, { exact: true }).first()).toBeVisible();
  }
  for (const stage of ["Report", "Evidence", "Contradictions", "Verification", "Confidence", "Decision"]) {
    await expect(page.getByText(stage, { exact: true }).first()).toBeVisible();
  }
  await expect(page.getByText("Partial implementation", { exact: true })).toBeVisible();
  await expect(page.getByText("Planned", { exact: true }).first()).toBeVisible();
});

test("inspects persisted evidence and exposes its classification filter", async ({ page }) => {
  await signIn(page);
  await page.goto("/evidence");

  await expect(page.getByRole("heading", { name: "Evidence Explorer", exact: true })).toBeVisible();
  await expect(page.getByLabel("Search evidence")).toBeVisible();
  await expect(page.getByLabel("Evidence classification")).toBeVisible();
  await page.getByLabel("Evidence classification").selectOption("unverified_model_knowledge");
  await expect(page.locator("body")).not.toContainText("Application error");
});

test("adopts a proposed decision only through the authenticated owner action", async ({ page }) => {
  let status: "proposed" | "accepted" = "proposed";
  const snapshot = () => ({
    source: "live",
    backendStatus: "healthy",
    fetchedAt: "2026-09-20T12:00:00.000Z",
    agents: [], missions: [], activities: [], approvals: [], devices: [], deviceJobs: [],
    records: { projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [], evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [] },
    totals: { sessions: 1, runs: 1, jobs: 1, decisions: 1, results: 1, evidence: 3, artifacts: 1, devices: 0, deviceJobs: 0 },
    certificates: [{
      id: "ADR-901", recordId: "decision-epistemic", status, agent: "Rori", mission: "project-epistemic",
      action: "Hold rollout until baseline evidence is retrieved", confidence: 82, risk: 34,
      blastRadius: "Advisory record", policy: "Explicit owner authority", approval: status,
      result: "Canary rollout", hash: "sha256:epistemic-test…", timestamp: "2026-09-20T12:00:00.000Z",
    }],
  });
  await page.route("**/api/control-plane/snapshot", async (route) => {
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(snapshot()) });
  });
  await page.route("**/api/control-plane/decisions/decision-epistemic/accept", async (route) => {
    expect(route.request().method()).toBe("POST");
    status = "accepted";
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: "decision-epistemic", status }) });
  });

  await signIn(page);
  await page.goto("/decisions");
  await expect(page.getByText("ADR-901", { exact: true })).toBeVisible();
  await expect(page.getByText("proposed", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Accept decision", exact: true }).click();
  await expect(page.getByText("accepted", { exact: true }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Accept decision", exact: true })).toHaveCount(0);
});
