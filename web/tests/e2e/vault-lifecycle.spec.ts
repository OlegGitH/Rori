import { expect, test, type Page } from "./fixtures/paced";

// Real browser and local authentication; vault mutations are intercepted. No
// provider credentials, paid requests or production secret changes are needed.
const fixture = (id: string, label: string) => ({ id, provider: "openai", label, base_url: "", workspace_id: "", last_four: "test", status: "active", key_version: 1, created_at: "2026-10-24T12:00:00Z", updated_at: "2026-10-24T12:00:00Z", last_used_at: null, last_tested_at: null, last_test_status: null, last_test_model: "", last_test_latency_ms: null });
const json = (body: unknown, status = 200) => ({ status, contentType: "application/json", body: JSON.stringify(body) });
async function openVault(page: Page) {
  test.setTimeout(90000);
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  const origin = process.env.JARVIS_E2E_BASE_URL ?? "http://127.0.0.1:3000";
  const token = process.env.JARVIS_E2E_TOKEN;
  if (!token) throw new Error("JARVIS_E2E_TOKEN is required");
  expect((await page.request.post("/api/auth/login", { headers: { Origin: origin }, data: { token } })).ok()).toBe(true);
  await page.goto("/settings/vault");
  await expect(page.getByRole("heading", { name: "Provider Credential Vault", exact: true })).toBeVisible();
}
const row = (page: Page, label = "First test key") => page.getByRole("row").filter({ hasText: label });

test("rotation drafts are cleared when a different credential is selected", async ({ page }) => {
  await page.route("**/api/control-plane/vault/credentials", route => route.fulfill(json([fixture("one", "First test key"), fixture("two", "Second test key")])));
  await openVault(page);
  await row(page).getByRole("button", { name: "Rotate", exact: true }).click();
  await page.getByPlaceholder("New secret", { exact: true }).fill("fake-first-key-draft");
  await row(page, "Second test key").getByRole("button", { name: "Rotate", exact: true }).click();
  await expect(page.getByPlaceholder("New secret", { exact: true })).toHaveValue("");
  await expect(row(page, "Second test key").getByRole("button", { name: "Replace key", exact: true })).toBeDisabled();
});

test("rotating a tested credential removes its previous connection result", async ({ page }) => {
  let tests = 0, rotations = 0;
  await page.route("**/api/control-plane/vault/credentials/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/test")) { tests++; await route.fulfill(json({ provider: "openai", model: "fixture-model", status: "connected", latency_ms: 9, checked_at: "2026-10-24T12:00:00Z" })); }
    else if (path.endsWith("/rotate")) { rotations++; expect(route.request().postDataJSON().secret).toBe("fake-new-key-value"); await route.fulfill(json({ ...fixture("one", "First test key"), last_four: "next" })); }
    else throw new Error("Unexpected vault mutation: " + path);
  });
  await page.route("**/api/control-plane/vault/credentials", route => route.fulfill(json([fixture("one", "First test key")])));
  await openVault(page);
  await row(page).getByRole("button", { name: "Test", exact: true }).click();
  expect(tests).toBe(0);
  await row(page).getByRole("button", { name: "Run test", exact: true }).click();
  await expect(row(page).getByText("Connected", { exact: true })).toBeVisible();
  await row(page).getByRole("button", { name: "Close", exact: true }).click();
  await row(page).getByRole("button", { name: "Rotate", exact: true }).click();
  await page.getByPlaceholder("New secret", { exact: true }).fill("fake-new-key-value");
  await row(page).getByRole("button", { name: "Replace key", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "was rotated" })).toBeVisible();
  await row(page).getByRole("button", { name: "Test", exact: true }).click();
  await expect(row(page).getByText("Connected", { exact: true })).toHaveCount(0);
  expect(tests).toBe(1); expect(rotations).toBe(1);
});

test("a failed test stays disconnected and revocation requires a second click", async ({ page }) => {
  let revocations = 0;
  await page.route("**/api/control-plane/vault/credentials/one/test", route => route.fulfill(json({ provider: "openai", model: "fixture-model", status: "failed", error: "Fixture billing failure", latency_ms: 9, checked_at: "2026-10-24T12:00:00Z" }, 402)));
  await page.route("**/api/control-plane/vault/credentials/one", async route => {
    expect(route.request().method()).toBe("DELETE"); revocations++;
    await route.fulfill(json({ ...fixture("one", "First test key"), status: "revoked" }));
  });
  await page.route("**/api/control-plane/vault/credentials", route => route.fulfill(json([fixture("one", "First test key")])));
  await openVault(page);
  await row(page).getByRole("button", { name: "Test", exact: true }).click();
  await row(page).getByRole("button", { name: "Run test", exact: true }).click();
  await expect(row(page).getByText("Fixture billing failure", { exact: true })).toBeVisible();
  await expect(row(page).getByText("Connected", { exact: true })).toHaveCount(0);
  await row(page).getByRole("button", { name: "Close", exact: true }).click();
  await row(page).getByRole("button", { name: "Revoke", exact: true }).click(); expect(revocations).toBe(0);
  await row(page).getByRole("button", { name: "Confirm revoke", exact: true }).click();
  await expect(row(page).getByText("revoked", { exact: true })).toBeVisible(); expect(revocations).toBe(1);
});
