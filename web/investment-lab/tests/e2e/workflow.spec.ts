import { expect, test } from "@playwright/test";

test.beforeEach(async ({ page }) => {
  if (!process.env.JARVIS_E2E_TOKEN) throw new Error("JARVIS_E2E_TOKEN required");
  await page.goto("/login");
  await page.getByLabel("Personal access token").fill(process.env.JARVIS_E2E_TOKEN);
  await page.getByRole("button", { name: "Open workspace" }).click();
  await expect(page).toHaveURL(/\/$/);
  await page.goto("/research");
  await expect(page.getByRole("heading", { name: "Research, with a reason." })).toBeVisible();
});

test("explains the task, data and review distinction with a working guide", async ({ page }) => {
  await expect(page.getByRole("heading", { name: "1. Save a question" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "2. Assign research" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "3. Review the evidence" })).toBeVisible();
  await expect(page.getByText("Task progress, market-data connection and financial confidence are separate.", { exact: false })).toBeVisible();
  await page.getByRole("link", { name: "Full guide", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Continue work with an Alien Agent", exact: true })).toBeVisible();
});

test("refreshes persisted work without starting a model or mutation", async ({ page }) => {
  const writes: string[] = [];
  page.on("request", (request) => { if (["POST", "PATCH", "DELETE", "PUT"].includes(request.method()) && new URL(request.url()).pathname.startsWith("/api/")) writes.push(new URL(request.url()).pathname); });
  await page.getByRole("button", { name: "Refresh task status", exact: true }).click();
  await expect(page.getByRole("button", { name: "Refresh task status", exact: true })).toBeEnabled();
  await expect(page.getByRole("heading", { name: "Research proposals & reports", exact: true })).toBeVisible();
  expect(writes).toEqual([]);
});

test("keeps workflow and task navigation readable on mobile", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("link", { name: "Proposals & reports", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Research proposals & reports", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await expect(page.getByRole("button", { name: "Refresh task status", exact: true })).toBeVisible();
});
