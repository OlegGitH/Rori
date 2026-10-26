import { expect, test } from "@playwright/test";

test("Grammarly body attributes do not warn and the login form still hydrates", async ({ page }) => {
  const hydrationWarnings: string[] = [];
  page.on("console", (message) => {
    if (/hydrated|hydration|didn't match|did not match/i.test(message.text())) hydrationWarnings.push(message.text());
  });
  // Emulate an extension changing the DOM before React loads, not a server prop.
  await page.route("**/login", async (route) => {
    const response = await route.fetch();
    const body = (await response.text()).replace(/<body(?=[\s>])/, '<body data-new-gr-c-s-loaded="9.22.0"');
    await route.fulfill({ response, body });
  });
  await page.route("**/api/login", (route) => route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "Invalid or expired token." }) }));
  await page.goto("/login");
  await expect(page.locator("body")).toHaveAttribute("data-new-gr-c-s-loaded", "9.22.0");
  await page.getByLabel("Personal access token").fill("credential-free-fixture");
  await page.getByRole("button", { name: "Open workspace" }).click();
  await expect(page.locator("p[role=alert]")).toHaveText("Invalid or expired token.");
  expect(hydrationWarnings).toEqual([]);
});
