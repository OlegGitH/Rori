import { test, expect } from "@playwright/test";
const id = "11111111-1111-4111-8111-111111111111";
test.beforeEach(async ({ page, request }) => {
  await request.post("http://127.0.0.1:3611/fixture/reset", { headers: { Authorization: "Bearer fixture" } });
  await page.context().addCookies([{ name: "science_access", value: "fixture", url: "http://127.0.0.1:3610", httpOnly: true }]);
  await page.addInitScript(() => localStorage.setItem("science-onboarding-v1", "seen"));
  await page.goto(`/experiments/${id}`);
  await expect(page.getByRole("heading", { name: "Versioned reference protocol", exact: true })).toBeVisible();
});
test("locking restores the preregistered fixture setting after a temporary selection", async ({ page }) => {
  const setting = page.getByRole("combobox", { name: "Failure mode", exact: true });
  await setting.selectOption("network_partition");
  await page.getByRole("button", { name: "Lock confirmatory method", exact: true }).click();
  await expect(setting).toBeDisabled();
  await expect(setting).toHaveValue("agent_crash");
  await page.getByRole("button", { name: "Run synthetic fixture", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Completed local fixture", exact: true })).toBeVisible();
});
test("review retries preserve a key while a saved revision gets a new review", async ({ page }) => {
  const keys: string[] = [];
  await page.route("**/api/review", async route => {
    keys.push(route.request().headers()["idempotency-key"]);
    await route.fulfill({ status: keys.length === 1 ? 503 : 202, contentType: "application/json", body: JSON.stringify(keys.length === 1 ? { error: "Temporary fixture failure" } : { id: `review-${keys.length}` }) });
  });
  const ask = page.getByRole("button", { name: "Ask Rori to review", exact: true });
  await ask.click();
  await expect(page.getByRole("alert").filter({ hasText: "Temporary fixture failure" })).toHaveText("Temporary fixture failure");
  await ask.click();
  await expect(page.getByRole("link", { name: "Inspect durable review in Rori" })).toHaveAttribute("href", /\/runs\/review-2$/);
  expect(keys[1]).toBe(keys[0]);
  await page.getByRole("button", { name: "Edit record", exact: true }).click();
  await page.getByRole("dialog").getByLabel("Title", { exact: true }).fill("Revised reference protocol");
  await page.getByRole("dialog").getByRole("button", { name: "Save research record", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Revised reference protocol", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Inspect durable review in Rori" })).toHaveCount(0);
  await ask.click();
  await expect(page.getByRole("link", { name: "Inspect durable review in Rori" })).toHaveAttribute("href", /\/runs\/review-3$/);
  expect(keys[2]).not.toBe(keys[1]);
});
