import { test, expect, type Page } from "@playwright/test";
// Browser fixture for articles: mock API, the real Go parse of article.md.
const article = "55555555-5555-4555-8555-555555555555";
const shots = process.env.SCREENSHOT_DIR;
const placeCaret = (el: HTMLTextAreaElement, where: string) => { el.focus(); const at = where === "start" ? 0 : el.value.length; el.setSelectionRange(at, at); };
const shot = async (page: Page, name: string) => { if (shots) await page.screenshot({ path: `${shots}/${name}.png`, fullPage: false }); };
test.beforeEach(async ({ page, request }) => {
  await request.post("http://127.0.0.1:3611/fixture/reset", { headers: { Authorization: "Bearer fixture" } });
  await page.context().addCookies([{ name: "science_access", value: "fixture", url: "http://127.0.0.1:3610", httpOnly: true }]);
  await page.addInitScript(() => localStorage.setItem("science-onboarding-v1", "seen"));
  await page.setViewportSize({ width: 1440, height: 900 });
});

test("previews, autosaves with the draft version and freezes a revision", async ({ page }) => {
  await page.goto("/articles");
  await shot(page, "articles");
  await page.getByRole("link", { name: /Origin-bound authority/ }).click();
  const preview = page.locator(".manuscript");
  await expect(preview.locator("figcaption")).toContainText("Figure 1.");
  await expect(preview.locator(".cite").first()).toHaveText("(Smith et al., 2020)");
  await expect(preview.locator("caption")).toContainText("Table 1.");
  await expect(preview.locator(".equation-number")).toHaveText("(1)");
  await expect(preview.locator("a.xref").first()).toHaveText(/Figure\s1/);
  await expect(preview.locator(".katex").first()).toBeVisible();
  await shot(page, "editor");
  const editor = page.getByRole("textbox", { name: "Article source" });
  const saved = page.waitForRequest(r => r.method() === "PUT" && r.url().endsWith(`/api/science/articles/${article}`));
  await editor.evaluate(placeCaret, "end");
  await page.keyboard.type("\nA new closing sentence.");
  await expect(page.getByRole("status").filter({ hasText: "Unsaved changes" })).toBeVisible();
  const request = await saved;
  expect(request.headers()["idempotency-key"]).toMatch(/^[0-9a-f-]{36}$/);
  expect(request.postDataJSON().version).toBe(1);
  expect(request.postDataJSON().body).toContain("A new closing sentence.");
  await expect(page.getByText("Saved · v2")).toBeVisible();
  await page.getByRole("button", { name: /^Save revision/ }).click();
  await page.getByLabel("What changed in this revision?").fill("First complete draft");
  await page.getByRole("button", { name: "Save revision 1" }).click();
  await expect(page.locator(".revision-row").first()).toContainText("r1");
  await expect(page.locator(".revision-row").first()).toContainText("First complete draft");
  await shot(page, "revisions");
});

test("keeps the author's text when someone else saved first", async ({ page }) => {
  await page.route(`**/api/science/articles/${article}`, async route => {
    if (route.request().method() !== "PUT") return route.fallback();
    await route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({ error: "the article changed elsewhere (now version 7); reload to continue" }) });
  });
  await page.goto(`/articles/${article}`);
  const editor = page.getByRole("textbox", { name: "Article source" });
  await editor.evaluate(placeCaret, "end");
  await page.keyboard.type("\nMy unsaved paragraph.");
  await expect(page.getByRole("alert").filter({ hasText: "changed elsewhere" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy my text" })).toBeVisible();
  await expect(editor).toHaveValue(/My unsaved paragraph\./);
});

test("inserts a citation and shows the checks", async ({ page }) => {
  await page.goto(`/articles/${article}`);
  const editor = page.getByRole("textbox", { name: "Article source" });
  await editor.evaluate(placeCaret, "start");
  await page.getByRole("button", { name: "Cite", exact: true }).click();
  await page.getByRole("button", { name: /@smith2020/ }).click();
  await expect(editor).toHaveValue(/^\[@smith2020\]# Introduction/);
  await page.getByRole("button", { name: /^Checks/ }).click();
  await expect(page.getByRole("heading", { name: "No problems found" })).toBeVisible();
  await expect(page.locator(".outline")).toContainText("Results");
});

test("lists versioned files and bibliography entries", async ({ page }) => {
  await page.goto("/files");
  const row = page.getByRole("row").filter({ hasText: "figures/result.png" });
  await expect(row).toContainText("v1");
  await expect(page.getByText(/of 1\.00 GiB/)).toBeVisible();
  await shot(page, "files");
  await page.goto("/bibliography");
  await expect(page.getByText("@smith2020", { exact: true })).toBeVisible();
  await expect(page.getByText("DOI not checked")).toBeVisible();
  await shot(page, "bibliography");
});
