import { expect, test, type Page } from "./fixtures/paced";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";
import { sampleProject } from "./fixtures/project";

async function signIn(page: Page) {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.RORI_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

const json = (value: unknown) => ({ status: 200, contentType: "application/json", body: JSON.stringify(value) });

test("highlights the owning area on tab and detail pages", async ({ page }) => {
  await signIn(page);
  const navigation = page.getByRole("navigation", { name: "Control plane modules" });
  await page.goto("/settings/vault");
  await expect(navigation.getByRole("link", { name: "Settings", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("navigation", { name: "Settings pages" }).getByRole("link", { name: "Credential vault", exact: true })).toHaveAttribute("aria-current", "page");
  await page.goto("/execution-queues");
  await expect(navigation.getByRole("link", { name: "Runs", exact: true })).toHaveAttribute("aria-current", "page");
  await page.goto("/dashboard");
  await expect(page.getByRole("navigation", { name: /pages$/ })).toHaveCount(0);
});

test("authority selections refresh immediately and ignore an older response", async ({ page }) => {
  const subjects = [
    { id: "jarvis", label: "Rori", kind: "agent" },
    { id: "device-a", label: "Test computer A", kind: "device" },
    { id: "device-b", label: "Test computer B", kind: "device" },
  ];
  let releaseOld!: () => void;
  const oldResponse = new Promise<void>((resolve) => { releaseOld = resolve; });
  await page.route("**/api/control-plane/platform/authority**", async (route) => {
    const id = new URL(route.request().url()).searchParams.get("subject") ?? "jarvis";
    if (id === "device-a") await oldResponse;
    await route.fulfill(json({
      subject: subjects.find((subject) => subject.id === id) ?? subjects[0], subjects,
      capabilities: [{ group: "Files", capability: "workspace.read", decision: "allowed", source: `grant:${id}` }],
    }));
  });
  await signIn(page);
  await page.goto("/authority");
  await expect(page.getByText("Effective authority · Rori", { exact: true })).toBeVisible();
  const requested = page.waitForRequest((request) => request.url().includes("subject=device-a"));
  await page.getByRole("button", { name: /Test computer A/ }).click();
  await requested;
  await page.getByRole("button", { name: /Test computer B/ }).click();
  await expect(page.getByText("Effective authority · Test computer B", { exact: true })).toBeVisible();
  const oldDelivered = page.waitForResponse((response) => response.url().includes("subject=device-a"));
  releaseOld();
  await oldDelivered;
  await expect(page.getByText("Effective authority · Test computer B", { exact: true })).toBeVisible();
  await expect(page.getByText("grant:device-a", { exact: true })).toHaveCount(0);
});

test("an unavailable backend displays an error and never invents evidence or totals", async ({ page }) => {
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill({
    status: 503, contentType: "application/json", body: JSON.stringify({ error: "Snapshot temporarily unavailable" }),
  }));
  await signIn(page);
  await expect(page.getByRole("alert").filter({ hasText: "Snapshot temporarily unavailable" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Backend offline", exact: true })).toBeVisible();
  await expect(page.getByText("No evidence yet", { exact: true })).toBeVisible();
  await expect(page.getByText("Verified posture", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Offline · saved events", { exact: true })).toBeVisible();
  await page.goto("/architecture");
  await expect(page.getByText("Showing demonstration data", { exact: true })).toHaveCount(0);
});

test("healthy snapshots and project selection survive blocked browser storage", async ({ page }) => {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  snapshot.records.projects = [sampleProject];
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  await page.addInitScript(() => {
    for (const key of ["getItem", "setItem", "removeItem"] as const) {
      Object.defineProperty(Storage.prototype, key, { value: () => { throw new DOMException("Storage blocked", "SecurityError"); } });
    }
  });
  // Avoid the standard sign-in helper's storage write in this test.
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.RORI_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(page.getByText("Polling 5s", { exact: true })).toBeVisible();
  await page.getByLabel("Project scope", { exact: true }).selectOption(sampleProject.id);
  await expect(page.getByRole("heading", { name: "Software Delivery — Command Center", exact: true })).toBeVisible();
  await expect(page.getByRole("alert").filter({ hasText: "Storage blocked" })).toHaveCount(0);
});

test("failed approval actions remain pending and show the server error", async ({ page }) => {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  snapshot.approvals = [{
    id: "APR-E2E", recordId: "approval-test", agent: "owner", mission: "Device control", action: "command.run",
    reason: "Test exact action", target: "device:test", risk: 72, blastRadius: "One computer",
    sensitivity: "Local", impact: "Execute command", reversible: false, confidence: 100, evidence: 1,
    status: "pending", proposalHash: "a".repeat(64), policy: "test-policy",
    proposal: { action: "command.run", device_id: "device-901", input: { argv: ["git", "status"], cwd: "." } },
  }];
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  await page.route("**/api/control-plane/approvals/approval-test/approve", (route) => route.fulfill({
    status: 409, contentType: "application/json", body: JSON.stringify({ error: "Approval proposal changed; inspect before retrying" }),
  }));
  await signIn(page);
  await page.goto("/approvals");
  await page.getByRole("button", { name: "Approve once", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Approval proposal changed" })).toBeVisible();
  await expect(page.getByText("APR-E2E", { exact: true })).toBeVisible();
  // The next healthy snapshot poll must not erase a failed operator action.
  await page.waitForTimeout(5500);
  await expect(page.getByRole("alert").filter({ hasText: "Approval proposal changed" })).toBeVisible();
  await page.getByRole("button", { name: "Dismiss error", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Approval proposal changed" })).toHaveCount(0);
});

test("unknown and disabled model profiles do not count as available", async ({ page }) => {
  await page.route("**/api/control-plane/models", (route) => route.fulfill(json({
    profiles: [
      { reference: "openai::verified", status: "available", mode: "auto" },
      { reference: "openai::unchecked", status: "unknown", mode: "auto" },
      { reference: "openai::disabled", status: "available", mode: "disabled" },
    ], policies: [], budget: { spent_today_usd: 0, settings: { daily_usd: null } },
  })));
  await signIn(page);
  const card = page.getByRole("region", { name: "At a glance" });
  await expect(card.getByText("1 of 3", { exact: true })).toBeVisible();
});

test("a failed readiness check stops loading and can be retried", async ({ page }) => {
  let checks = 0;
  await page.route("**/api/control-plane/readiness", (route) => {
    checks += 1;
    return route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "Worker readiness could not be checked" }) });
  });
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Readiness unavailable", exact: true })).toBeVisible();
  await expect(page.getByRole("alert").filter({ hasText: "Worker readiness could not be checked" })).toBeVisible();
  await page.getByRole("button", { name: "Check again", exact: true }).click();
  await expect.poll(() => checks).toBeGreaterThan(1);
});

test("topology keeps one orchestrator and refits when the screen becomes narrow", async ({ page }) => {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  snapshot.records.projects = [sampleProject]; // an empty installation shows the first steps instead
  snapshot.agents = [{ id: "agent-jarvis", name: "Rori", status: "idle", type: "Orchestrator" } as never];
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(json(snapshot)));
  // Topology also reads guest inventory. Keep this fixture independent of
  // assistants registered in the operator's actual workspace.
  await page.route(/\/api\/control-plane\/platform\/alien-(?:agents|tasks)$/, (route) => route.fulfill(json([])));
  await signIn(page);
  const graph = page.locator(".react-flow");
  await graph.scrollIntoViewIfNeeded();
  await expect(graph.locator(".react-flow__node")).toHaveCount(3);
  await expect(graph.locator(".react-flow__node").filter({ hasText: "Rori" })).toHaveCount(1);
  await page.setViewportSize({ width: 390, height: 844 });
  await graph.scrollIntoViewIfNeeded();
  await expect.poll(() => graph.evaluate((container) => {
    const bounds = container.getBoundingClientRect();
    return [...container.querySelectorAll(".react-flow__node")].every((node) => {
      const rect = node.getBoundingClientRect();
      return rect.width > 0 && rect.left >= bounds.left - 1 && rect.right <= bounds.right + 1;
    });
  })).toBe(true);
});
