import { expect, test, type Page } from "@playwright/test";
async function login(page: Page) {
  if (!process.env.JARVIS_E2E_TOKEN) throw new Error("Isolated test token required");
  await page.goto("/login");
  await page.getByLabel("Personal access token").fill(process.env.JARVIS_E2E_TOKEN);
  await page.getByRole("button", { name: "Open workspace" }).click();
  await expect(page).toHaveURL(/\/$/);
  await page.goto("/research");
  await expect(page.getByRole("heading", { name: "Research, with a reason." })).toBeVisible();
}
test("every card has backend status; hover shows unknown sync and confidence without invented values", async ({ page }) => {
  const errors: string[] = []; page.on("pageerror", (error) => errors.push(error.message));
  await login(page);
  expect(await page.getByRole("button", { name: /^Status for / }).count()).toBe(await page.locator(".idea-card").count());
  const status = page.getByRole("button", { name: "Status for Volume expansion research", exact: true });
  const received = page.waitForResponse((response) => /\/api\/ideas\/[^/]+\/status$/.test(response.url()));
  await status.hover();
  const response = await received; expect(response.status()).toBe(200);
  const data = await response.json();
  expect(data).toMatchObject({ data_state: "not_connected", model_state: "not_run", last_synced_at: null, upside_probability: null, analysis_confidence: null });
  expect(data.status_checked_at).toBeTruthy();
  const detail = page.getByRole("region", { name: "Monitoring details for Volume expansion research" });
  await expect(detail).toBeVisible(); await expect(detail.getByRole("status")).toHaveText("Status read from Rori");
  await expect(detail.locator("dl")).toContainText("Never synced");
  await expect(detail.locator("dl")).toContainText("No comparable history");
  await expect(detail.locator("dl")).toContainText("UTC");
  expect(await detail.locator("dl").innerText()).not.toMatch(/\d+%/);
  await page.mouse.move(0, 0); await expect(detail).toBeHidden();
  expect(errors).toEqual([]);
});
test("keyboard focus opens status and Escape dismisses it", async ({ page }) => {
  await login(page);
  const status = page.getByRole("button", { name: "Status for Volume expansion research", exact: true });
  await status.focus(); await page.keyboard.press("Tab"); await page.keyboard.press("Shift+Tab");
  await expect(status).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Escape"); await expect(status).toHaveAttribute("aria-expanded", "false");
  await expect(status).toBeFocused();
});
test.describe("touch device", () => {
  test.use({ hasTouch: true });
  test("mobile tap pins and dismisses the details without overflowing the viewport", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 }); await login(page);
  const status = page.getByRole("button", { name: "Status for Volume expansion research", exact: true });
  await status.tap();
  const detail = page.getByRole("region", { name: "Monitoring details for Volume expansion research" });
  await expect(detail).toBeVisible();
  const bounds = await detail.boundingBox(); expect(bounds).toBeTruthy();
  expect(bounds!.x).toBeGreaterThanOrEqual(0); expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(390);
  await page.getByRole("button", { name: "Close monitoring details" }).tap(); await expect(detail).toBeHidden();
});
});
test("backend failure stays visible and does not create connected or confident telemetry", async ({ page }) => {
  await login(page);
  await page.route("**/api/ideas/*/status", (route) => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "Status unavailable" }) }));
  const status = page.getByRole("button", { name: "Status for Volume expansion research", exact: true });
  await status.hover();
  const detail = page.getByRole("region", { name: "Monitoring details for Volume expansion research" });
  await expect(detail.getByRole("status")).toContainText("Status unavailable");
  await expect(status).toContainText("Status unavailable");
  await expect(detail.locator("dl")).toContainText("Never synced");
  expect(await detail.locator("dl").innerText()).not.toMatch(/\d+%/);
});
