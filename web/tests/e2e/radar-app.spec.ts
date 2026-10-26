import { expect, test, type Page } from "./fixtures/paced";

const token = process.env.JARVIS_E2E_TOKEN;

async function signIn(page: Page) {
  if (!token) throw new Error("JARVIS_E2E_TOKEN is required");
  await page.goto("/login");
  await page.getByLabel("Personal access token").fill(token);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/radar$/);
}

test("uses an independent secure session and loads its persisted overview", async ({ page, context }) => {
  await page.goto("/radar");
  await expect(page).toHaveURL(/\/login\?returnTo=%2Fradar$/);
  await signIn(page);
  await expect(page.getByRole("heading", { name: "World Future Radar", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "World in 30 seconds", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Rori source-search agent", exact: true })).toBeVisible();
  await expect(page.getByText(/Last checked:/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Search and update", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Source news line", exact: true })).toBeVisible();
  const liveReference = page.getByRole("link", { name: /Open source:/ }).first();
  await expect(liveReference).toHaveAttribute("href", /^https:\/\//);
  await expect(liveReference).toHaveAttribute("rel", "noopener noreferrer");
  const cookie = (await context.cookies()).find((item) => item.name === "radar_access");
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: "Strict" });
});

test("navigates events, forecasts, changes, and the latest report without runtime errors", async ({ page }) => {
  const runtimeErrors: string[] = [];
  page.on("console", (message) => { if (message.type() === "error") runtimeErrors.push(message.text()); });
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Five priority catalog entries", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "What changed?", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "What should I watch?", exact: true })).toBeVisible();
  await page.getByRole("button", { name: /Explore development/ }).first().click();
  const panel = page.getByRole("dialog", { name: "Long-running agent runtime enters enterprise pilot" });
  await expect(panel).toBeVisible();
  await expect(panel.getByRole("heading", { name: "Cause → consequence", exact: true })).toBeVisible();
  await expect(panel.getByRole("heading", { name: "What if?", exact: true })).toBeVisible();
  await expect(panel.getByRole("heading", { name: "Evidence", exact: true })).toBeVisible();
  await panel.getByRole("link", { name: "Open full analysis" }).click();
  await expect(page).toHaveURL(/\/events\/agent-runtime-enterprise-pilot$/);
  await expect(page.getByRole("heading", { name: "Long-running agent runtime enters enterprise pilot", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "References and provenance", exact: true })).toBeVisible();
  const reference = page.getByRole("link", { name: "Open original reference" }).first();
  await expect(reference).toHaveAttribute("href", /^https?:\/\//);
  await expect(reference).toHaveAttribute("rel", "noopener noreferrer");
  await page.goto("/predictions/enterprise-agent-control");
  await expect(page.getByRole("heading", { name: "Enterprise agent-control infrastructure becomes standard", exact: true })).toBeVisible();
  await expect(page.getByText("Confidence history", { exact: true })).toBeVisible();
  await expect(page.getByText("Evidence ledger", { exact: true })).toBeVisible();
  await page.goto("/changes");
  await expect(page.getByRole("heading", { name: "What Changed?", exact: true })).toBeVisible();
  await page.goto("/reports/weekly/latest");
  await expect(page.getByRole("heading", { name: "Weekly intelligence brief", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "The week’s central judgment", exact: true })).toBeVisible();
  expect(runtimeErrors).toEqual([]);
});

test("keeps the news and reference journey usable on a mobile viewport", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await expect(page.getByRole("heading", { name: "World in 30 seconds", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Five priority catalog entries", exact: true })).toBeVisible();
  await page.getByRole("button", { name: /Why is this important?/ }).first().click();
  const panel = page.getByRole("dialog", { name: "Long-running agent runtime enters enterprise pilot" });
  await expect(panel).toBeVisible();
  await expect(panel.getByText("Who is affected:", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Close", exact: true }).click();
  await expect(panel).toBeHidden();
});

test("reads persisted science features, filters disciplines and inspects source provenance", async ({ page }) => {
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Science worth understanding", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "All science", exact: true }).click();
  await expect(page).toHaveURL(/\/science$/);
  await expect(page.getByRole("heading", { name: "A wider view of discovery.", exact: true })).toBeVisible();
  await expect(page.getByText(/Editorial review pending/)).toBeVisible();
  await expect(page.getByText(/Last source check:/)).toBeVisible();
  await page.getByLabel("Science discipline").selectOption("quantum");
  const phonon = page.getByRole("link", { name: /Watching sound change one quantum at a time/ });
  await expect(phonon).toBeVisible();
  await expect(page.getByRole("link", { name: /Two routes around a cancer drug target/ })).toHaveCount(0);
  await phonon.click();
  await expect(page.getByRole("heading", { name: "Watching sound change one quantum at a time", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "What we do not know yet", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "References and provenance", exact: true })).toBeVisible();
  await expect(page.getByText(/1,066 words/)).toBeVisible();
  await expect(page.getByLabel("Article revision")).toHaveValue("1");
  const reference = page.getByRole("link", { name: "Open original reference" }).first();
  await expect(reference).toHaveAttribute("href", "https://news.stanford.edu/stories/2026/09/first-real-time-quantum-jump-sound");
  await expect(reference).toHaveAttribute("rel", "noopener noreferrer");
  await page.getByRole("link", { name: "Source [science]", exact: true }).click();
  await expect(page).toHaveURL(/#source-science$/);
  await expect(page.locator("#source-science")).toContainText("restricted");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Watching sound change one quantum at a time", exact: true })).toBeVisible();
});

test("science reading supports mobile navigation without horizontal overflow", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto("/science");
  await page.getByLabel("Search science articles").fill("heat travels");
  await page.getByRole("link", { name: /When heat travels like a wave/ }).click();
  await expect(page.getByRole("heading", { name: "When heat travels like a wave", exact: true })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Article contents" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.getByRole("link", { name: "References and provenance", exact: true }).click();
  await expect(page.locator("#references")).toBeInViewport();
});
