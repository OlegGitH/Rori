import { expect, test, type Page } from "./fixtures/paced";

test.use({ serviceWorkers: "block" });
test.beforeEach(async ({ page }) => {
  test.setTimeout(120_000);
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const response = await page.request.post("/api/auth/login", { headers: { Origin: process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000" }, data: { token: process.env.JARVIS_E2E_TOKEN ?? "1234" } });
  expect(response.ok()).toBe(true);
});

async function fixture(page: Page) {
  const response = await page.request.get("/api/control-plane/models/advisor?days=30");
  expect(response.ok()).toBe(true);
  const data = await response.json();
  data.apinex.enabled = true;
  data.usage.totals = { ...data.usage.totals, total_tokens: 125, input_tokens: 100, output_tokens: 25, priced_cost_usd: 0.25, conservative_cost_usd: 0.02, missing_usage_attempts: 1 };
  data.budget.settings.daily_usd = 10; data.budget.spent_today_usd = 4;
  data.budget.settings.monthly_usd = 100; data.budget.spent_month_usd = 70;
  const worker = { id: "a".repeat(32), agent_id: "b".repeat(32), project_id: "", name: "Claude widget fixture", runtime: "claude", model: "test-model", max_tasks: 3, tasks_started: 3, desired_state: "running", observed_state: "ready", last_seen: new Date().toISOString(), deadline_at: null, observed_token_chunks: 1, observed_tokens_total: 700, quota_blocked: false };
  await page.route("**/api/control-plane/models/advisor?*", route => route.fulfill({ json: data }));
  await page.route("**/api/control-plane/platform/alien-runtime-workers", route => route.fulfill({ json: [worker] }));
  return { data, worker };
}

test("fixture: separates API use, configured headroom and Alien capacity; checks allowance only on click", async ({ page }) => {
  await fixture(page);
  let balanceChecks = 0;
  const writes: string[] = [];
  page.on("request", request => { if (request.method() !== "GET" && request.url().includes("/api/control-plane/")) writes.push(request.url()); });
  await page.route("**/api/control-plane/platform/integrations/apinex/balance", route => { balanceChecks++; return route.fulfill({ json: { fetched_at: "2026-10-21T08:00:00Z", data: { wallet_usd: 0, free_tokens_remaining: 0, subscription_tokens_remaining: null } } }); });
  await page.goto("/dashboard");
  const panel = page.getByTestId("usage-widget");
  await expect(panel.getByText("125", { exact: true })).toBeVisible();
  await expect(panel.getByText("$6.00", { exact: true })).toBeVisible();
  await expect(panel.getByText("$30.00", { exact: true })).toBeVisible();
  await panel.locator("summary").filter({ hasText: "View worker capacity" }).click();
  await expect(panel.getByText("700", { exact: true })).toBeVisible();
  await expect(panel.getByText("Task limit reached", { exact: true })).toBeVisible();
  expect(balanceChecks).toBe(0);
  await panel.getByRole("button", { name: "Check APINex allowance" }).click();
  await expect(panel.getByText("Account observation:", { exact: false })).toBeVisible();
  await expect(panel.locator("dd").filter({ hasText: /^Not reported$/ })).toHaveCount(1);
  await expect(panel.locator("dd").filter({ hasText: /^0$/ })).toHaveCount(1);
  expect(balanceChecks).toBe(1); expect(writes).toEqual([]);
  await page.setViewportSize({ width: 390, height: 844 });
  await panel.locator("summary").filter({ hasText: "Provider connections" }).click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await panel.screenshot({ path: "../artifacts/usage-widget-20261021/widget-mobile.png" });
});

test("fixture: disabling persists across reloads, skips widget polling and does not control workers", async ({ page }) => {
  await fixture(page); await page.goto("/dashboard");
  const panel = page.getByTestId("usage-widget");
  await expect(panel.getByText("125", { exact: true })).toBeVisible();
  await panel.getByRole("switch", { name: "Show usage widget" }).uncheck();
  await expect(panel.getByTestId("usage-widget-content")).toHaveCount(0);
  let advisorReads = 0, workerReads = 0;
  page.on("request", request => { if (request.url().includes("/models/advisor")) advisorReads++; if (request.url().endsWith("/alien-runtime-workers")) workerReads++; });
  await page.reload(); await expect(panel.getByRole("switch")).not.toBeChecked();
  await expect(panel.getByText(/Widget polling is stopped/)).toBeVisible();
  await page.clock.install(); await page.clock.fastForward(65_000);
  expect(advisorReads).toBe(0); expect(workerReads).toBe(0);
  await panel.getByRole("switch").check();
  await expect(panel.getByText("125", { exact: true })).toBeVisible();
  expect(advisorReads).toBeGreaterThan(0); expect(workerReads).toBeGreaterThan(0);
});

test("fixture: refresh failures retain labeled saved data while other sources work", async ({ page }) => {
  await fixture(page); await page.goto("/dashboard");
  const panel = page.getByTestId("usage-widget");
  await expect(panel.getByText("125", { exact: true })).toBeVisible();
  await page.route("**/api/control-plane/models/advisor?*", route => route.fulfill({ status: 503, json: { error: "offline" } }));
  await panel.getByRole("button", { name: "Refresh usage", exact: true }).click();
  await expect(panel.getByRole("alert")).toContainText("API usage: Unavailable");
  await expect(panel.getByText("125", { exact: true })).toBeVisible();
  await panel.locator("summary").filter({ hasText: "View worker capacity" }).click();
  await expect(panel.getByText("700", { exact: true })).toBeVisible();
});

test("live: dashboard reads persisted usage and links to its operator documentation", async ({ page }) => {
  const response = await page.request.get("/api/control-plane/models/advisor?days=30");
  expect(response.ok()).toBe(true); const saved = await response.json();
  const errors: string[] = []; page.on("pageerror", error => errors.push(error.message));
  await page.goto("/dashboard");
  const panel = page.getByTestId("usage-widget");
  await expect(panel.getByText(saved.usage.totals.total_tokens.toLocaleString("en-US"), { exact: true })).toBeVisible();
  await panel.screenshot({ path: "../artifacts/usage-widget-20261021/widget-live.png" });
  await panel.getByRole("link", { name: "How this widget works" }).click();
  await expect(page.getByRole("heading", { name: "Tokens, budgets and Alien capacity" }).first()).toBeVisible();
  expect(errors).toEqual([]);
});
