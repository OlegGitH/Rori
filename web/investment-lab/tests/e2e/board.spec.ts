import { expect, test, type Page } from "@playwright/test";
async function login(page: Page) {
  const token = process.env.JARVIS_E2E_TOKEN;
  if (!token) throw new Error("JARVIS_E2E_TOKEN required; run against an isolated test workspace");
  await page.goto("/login"); await page.getByLabel("Personal access token").fill(token);
  await page.getByRole("button", { name: "Open workspace" }).click();
  await expect(page).toHaveURL(/\/$/);
  await page.goto("/research");
  await expect(page.getByRole("heading", { name: "Research, with a reason." })).toBeVisible();
}
test("requires login and keeps credentials out of JavaScript storage", async ({ page, context }) => {
  await page.goto("/"); await expect(page).toHaveURL(/\/login$/); await login(page);
  const cookie = (await context.cookies()).find((c) => c.name === "investment_access");
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: "Strict" });
  expect(await page.evaluate(() => ({ local: localStorage.length, session: sessionStorage.length, cookies: document.cookie }))).toEqual({ local: 0, session: 0, cookies: "" });
});
test("rejects an invalid token", async ({ page }) => {
  await page.goto("/login"); await page.getByLabel("Personal access token").fill("invalid-test-token");
  await page.getByRole("button", { name: "Open workspace" }).click();
  await expect(page.locator("p[role=alert]")).toHaveText("Invalid or expired token.");
});
test("reads example provenance, filters cards and inspects sources", async ({ page }) => {
  const failures: string[] = []; page.on("pageerror", (e) => failures.push(e.message));
  await login(page);
  await page.getByRole("button", { name: "Pattern", exact: true }).click();
  await page.getByLabel("Search research cards").fill("volume");
  await expect(page.locator(".idea-card")).toHaveCount(1);
  await expect(page.locator(".idea-card .example")).toHaveText("Example");
  await page.getByRole("button", { name: "Inspect Volume expansion research" }).click();
  const dialog = page.getByRole("dialog", { name: "Volume expansion research" });
  await expect(dialog.getByRole("heading", { name: "What would prove it wrong?" })).toBeVisible();
  await expect(dialog.getByRole("link")).toHaveAttribute("href", /^https:\/\//);
  await page.keyboard.press("Escape"); await expect(dialog).toBeHidden();
  expect(failures).toEqual([]);
});
test("saves a complete idea and retrieves it after reload", async ({ page }) => {
  const title = `E2E durable research ${crypto.randomUUID()}`;
  await login(page); await page.getByRole("button", { name: "New research card" }).click();
  const form = page.getByRole("dialog", { name: "Make the idea testable." });
  await form.getByLabel("Title", { exact: true }).fill(title);
  await form.getByLabel("Card type").selectOption("idea");
  await form.getByLabel("Market universe").fill("Test ETF universe"); await form.getByLabel("Time horizon").fill("Test period");
  for (const name of ["Hypothesis", "Reasoning and conditions", "Evidence and gaps", "Downside and uncertainty", "What would prove it wrong?", "Next research step"]) {
    await form.getByLabel(name, { exact: true }).fill("Isolated test fixture; no investment recommendation or trade.");
  }
  await form.getByRole("button", { name: "Save research card" }).click(); await expect(form).toBeHidden();
  await page.reload(); await expect(page.getByRole("heading", { name: title })).toBeVisible();
});
test("shows disconnected provider truth and rejects cross-origin writes", async ({ page }) => {
  await login(page);
  await expect(page.getByText("Prepared · keys needed", { exact: true })).toBeVisible();
  await expect(page.getByText("Documented · not connected", { exact: true })).toBeVisible();
  const response = await page.request.post("/api/ideas", { headers: { Origin: "https://untrusted.example" }, data: {} });
  expect(response.status()).toBe(403);
});
test("mobile board and dialogs remain usable without horizontal overflow", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 }); await login(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.getByRole("button", { name: "New research card" }).click();
  const dialog = page.getByRole("dialog", { name: "Make the idea testable." });
  await expect(dialog.getByLabel("Title", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Close new card" }).click(); await expect(dialog).toBeHidden();
  await expect(page.getByText("Illustrative shares", { exact: true })).toBeVisible();
});
test("renders the user guide and official connection setup links", async ({ page }) => {
  await page.goto("/guide");
  await expect(page.getByRole("heading", { name: "Investment Idea Lab", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Use the board", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Official MCP documentation", exact: true })).toHaveAttribute("href", "https://docs.alpaca.markets/us/docs/trading-api-mcp");
});
