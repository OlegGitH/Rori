import { expect, test, type Page } from "@playwright/test";

// Fly-Brain 0.1.2+ stores private ideas in the organization workspace behind
// sign-in. These checks run against the deployed app and only read: write,
// conflict, retry, migration and viewer behaviour are covered against a mock
// API in web/fly-brain/browser.test.mjs, so owner data is never changed here.
const token = process.env.JARVIS_E2E_TOKEN;

async function signIn(page: Page) {
  if (!token) throw new Error("JARVIS_E2E_TOKEN is required");
  await page.goto("/");
  if (await page.getByRole("heading", { name: "Sign in to the idea map" }).isVisible().catch(() => false)) {
    await page.getByLabel("Personal access token").fill(token);
    await page.getByRole("button", { name: "Sign in" }).click();
  }
  await expect(page.locator("body")).toHaveAttribute("data-workspace-mode", /private|public/);
}

test("anonymous visitors see only what the website-access policy allows", async ({ page }) => {
  await page.goto("/");
  const signInRequired = await page.getByRole("heading", { name: "Sign in to the idea map" }).isVisible();
  if (signInRequired) {
    // Private mode: no workspace content is served before authentication.
    await expect(page.locator(".idea-node")).toHaveCount(0);
    await expect(page.getByText("Public access shows bundled demonstration ideas.")).toBeVisible();
  } else {
    // Public mode: bundled demonstration ideas only, never the private workspace.
    await expect(page.locator("body")).toHaveAttribute("data-workspace-mode", "public");
    await expect(page.getByLabel("Fly-brain idea network")).toBeVisible();
  }
});

test("a signed-in operator gets the persisted workspace and an interactive map", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await signIn(page);
  await expect(page.locator("#workspace-status")).toContainText(/version \d+/);
  await expect(page.getByLabel("Fly-brain idea network")).toBeVisible();
  await expect(page.getByLabel("Core Fly Connectome")).toBeVisible();
  await expect(page.getByLabel("Filter ideas")).toBeVisible();
  const ideas = await page.locator(".idea-node").count();
  // An empty private workspace offers the bundled examples explicitly instead of inventing data.
  if (ideas === 0) await expect(page.locator("#copy-examples")).toBeVisible();
  else {
    await page.locator(".idea-node").first().click();
    await expect(page.locator("#drawer")).toBeVisible();
    await page.getByRole("button", { name: "Close details" }).click();
  }
  expect(errors).toEqual([]);
});

test("the workspace fits a phone screen without horizontal overflow", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await expect(page.getByLabel("Fly-brain idea network")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
});
