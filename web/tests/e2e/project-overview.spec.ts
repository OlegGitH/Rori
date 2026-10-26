import { expect, test, type Page } from "./fixtures/paced";
import { radarProject } from "./fixtures/project";

const planned = { ...radarProject, id: "planned", ref: "PRJ-PLAN", title: "Telegram Intelligence Inbox", description: "Organize forwarded posts into reviewed research folders.", development_status: "planning", deployment_status: "not_deployed", application_url: "" };
const archived = { ...radarProject, id: "archived", ref: "PRJ-OLD", title: "Archived study", description: "Historical project", status: "archived", application_url: "javascript:alert(1)" };
async function setup(page: Page) {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.JARVIS_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.route("**/api/control-plane/projects", (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ projects: [radarProject, planned, archived], objectives: [], runs: [] }) }));
  await page.goto("/project-overview");
  await expect(page.getByRole("heading", { name: "Project Overview", exact: true })).toBeVisible();
}

test("all projects have images; hover exposes description, safe links and saved status", async ({ page }) => {
  await setup(page);
  await expect(page.getByRole("article")).toHaveCount(3);
  const card = page.getByRole("article", { name: "World Future Radar project card" });
  await expect(card.getByText("online · recorded", { exact: true })).toBeVisible();
  await expect(card.getByText("Not tracked", { exact: true })).toBeVisible();
  await expect.poll(() => card.locator("img").evaluate((image: HTMLImageElement) => image.complete && image.naturalWidth > 0)).toBe(true);
  await card.hover();
  await expect(card.getByText(radarProject.description, { exact: true })).toBeVisible();
  await expect(card.getByRole("link", { name: "Open website", exact: true })).toHaveAttribute("href", new URL(radarProject.application_url).href);
  await expect(card.getByRole("link", { name: "Project board", exact: true })).toHaveAttribute("href", `/projects/${radarProject.id}`);
  const cardBounds = await card.boundingBox();
  const buttonBounds = await card.getByRole("button", { name: "Project details for World Future Radar", exact: true }).boundingBox();
  expect(buttonBounds!.x + buttonBounds!.width).toBeLessThanOrEqual(cardBounds!.x + cardBounds!.width);
  const unsafe = page.getByRole("article", { name: "Archived study project card" });
  await unsafe.hover(); await expect(unsafe.getByText("Website link not configured")).toBeVisible();
  await expect(unsafe.getByRole("link", { name: "Open website", exact: true })).toHaveCount(0);
});

test("keyboard can reveal, visit links and dismiss details", async ({ page }) => {
  await setup(page); await page.mouse.move(0, 0);
  const card = page.getByRole("article", { name: "World Future Radar project card" });
  const button = card.getByRole("button", { name: "Project details for World Future Radar", exact: true });
  await button.focus(); await expect(button).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Tab"); await expect(card.getByRole("link", { name: "Open website", exact: true })).toBeFocused();
  await page.keyboard.press("Escape"); await expect(button).toHaveAttribute("aria-expanded", "false");
  await expect(button).toBeFocused();
  await expect(card.getByText(radarProject.description, { exact: true })).toBeHidden();
});

test("filters include planned/archived projects and refresh failure preserves stale records", async ({ page }) => {
  await setup(page);
  await page.getByLabel("Search project overview").fill("Telegram");
  await expect(page.getByRole("article")).toHaveCount(1);
  await expect(page.getByText("No website link", { exact: true })).toBeVisible();
  await page.getByLabel("Search project overview").clear(); await page.getByLabel("Project status filter").selectOption("archived");
  await expect(page.getByRole("article")).toHaveCount(1);
  await page.route("**/api/control-plane/projects", (route) => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "Test backend outage" }) }));
  await page.getByRole("button", { name: "Refresh projects", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Showing the last loaded records" })).toBeVisible();
  await expect(page.getByRole("article", { name: "Archived study project card" })).toBeVisible();
});

test.describe("touch", () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });
  test("tap details stays readable and can be dismissed without hover", async ({ page }) => {
    await setup(page);
    const card = page.getByRole("article", { name: "Telegram Intelligence Inbox project card" });
    const button = card.getByRole("button", { name: "Project details for Telegram Intelligence Inbox", exact: true });
    await button.tap(); await expect(button).toHaveAttribute("aria-expanded", "true");
    await expect(card.getByText(planned.description, { exact: true })).toBeVisible();
    await expect(card.getByRole("link", { name: "Project board", exact: true })).toBeVisible();
    await button.tap(); await expect(button).toHaveAttribute("aria-expanded", "false");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
});
