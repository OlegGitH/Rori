import { expect, test } from "./fixtures/paced";
import { AUTH_COOKIE } from "../../src/lib/auth";
import { emptyControlPlaneSnapshot } from "../../src/services/empty-control-plane";

test("sign-in and install metadata present Rori", async ({ page, request }) => {
  await page.goto("/login");
  await expect(page).toHaveTitle("Rori Control Plane");
  await expect(page.getByText("Rori", { exact: true })).toBeVisible();
  const response = await request.get("/manifest.webmanifest");
  expect(response.ok()).toBe(true);
  expect(await response.json()).toMatchObject({ id: "/mobile", name: "Rori Mission Control", short_name: "Rori" });
});

test("authenticated desktop and mobile navigation use Rori without losing legacy sessions", async ({ page }) => {
  const origin = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  // UI fixture only: live token validation is exercised separately.
  await page.context().addCookies([{ name: AUTH_COOKIE, value: "branding-ui-fixture", url: origin, httpOnly: true }]);
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy";
  const fulfill = (body: unknown) => ({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  await page.route("**/api/control-plane/snapshot", (route) => route.fulfill(fulfill(snapshot)));
  await page.route("**/api/control-plane/readiness", (route) => route.fulfill(fulfill({ checks: [], status: "unknown" })));
  await page.route("**/api/auth/me", (route) => route.fulfill(fulfill({ id: "owner", name: "Fixture owner", role: "admin", memberships: [] })));
  const errors: string[] = []; page.on("pageerror", (error) => errors.push(error.message));
  await page.goto("/dashboard");
  await expect(page.getByText("Rori", { exact: true }).first()).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.getByRole("link", { name: "Rori", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});
