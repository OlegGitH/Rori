import { expect, test, type Page } from "./fixtures/paced";

async function signIn(page: Page) {
  const token = process.env.JARVIS_E2E_TOKEN;
  if (!token) throw new Error("JARVIS_E2E_TOKEN is required");
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(token);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  const skip = page.getByRole("button", { name: "Skip tour" });
  if (await skip.isVisible().catch(() => false)) await skip.click();
}

test("unknown worker availability never becomes a ready headline on mobile", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/control-plane/readiness", (route) => route.fulfill({
    contentType: "application/json", body: JSON.stringify({ status: "attention", generated_at: "2026-10-25T12:00:00Z", checks: [
      { key: "worker", label: "Worker polling", status: "attention", detail: "Temporal worker polling could not be checked. Worker availability is unknown; model observations do not prove it.", action: "/docs/operations", action_label: "Check workers" },
    ] }),
  }));
  await signIn(page);
  await expect(page.getByRole("heading", { name: "1 item needs attention", exact: true })).toBeVisible();
  await expect(page.locator("#readiness").getByText("Worker availability is unknown", { exact: false })).toBeVisible();
  await expect(page.getByRole("heading", { name: /Ready to run/ })).toHaveCount(0);
  await expect(page.locator("#readiness").getByRole("link", { name: "Check workers" })).toBeVisible();
  expect(await page.locator("main").evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
});

test("successful polling remains an observation with a capacity limitation", async ({ page }) => {
  await page.route("**/api/control-plane/readiness", (route) => route.fulfill({
    contentType: "application/json", body: JSON.stringify({ status: "ready", generated_at: "2026-10-25T12:00:00Z", checks: [
      { key: "worker", label: "Worker polling", status: "ok", detail: "1 workflow and 1 activity poller(s) observed within 90 seconds. This confirms recent polling, not execution capacity or task success." },
    ] }),
  }));
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Readiness checks passed", exact: true })).toBeVisible();
  await expect(page.getByText("not execution capacity or task success", { exact: false })).toBeVisible();
  await expect(page.getByText("from saved records and current service observations.", { exact: false })).toBeVisible();
});
