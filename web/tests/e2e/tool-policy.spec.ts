import { expect, test } from "./fixtures/paced";

test("tool policy re-enables with the backend contract and preserves mandatory command approval", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("jarvis:onboarding:v1", "complete"));
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(process.env.JARVIS_E2E_TOKEN ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  let mode = "disabled";
  const updates: string[] = [];
  await page.route(/\/api\/control-plane\/platform\/tools(?:\/|$)/, async (route) => {
    if (route.request().method() === "PUT") {
      mode = route.request().postDataJSON().mode;
      updates.push(mode);
      return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ mode }) });
    }
    return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ mcp_servers: [], tools: [{ name: "device_run_command", kind: "device", description: "Allowlisted command", risk: "high", roles: ["engineering"], effect: "Command", approvable: false, requires_approval: true, lockable: true, mode, note: "", granted_to: ["engineering"], calls_30d: 0, open_findings: 0, last_called: null }] }) });
  });
  await page.goto("/tools");
  const policy = page.getByLabel("Policy for device_run_command");
  await expect(policy).toHaveValue("disabled");
  await expect(page.getByText("Always requires exact approval", { exact: true })).toBeVisible();
  await expect(policy.locator('option[value="approval"]')).toHaveCount(0);
  await policy.selectOption("auto");
  await expect(policy).toHaveValue("auto");
  expect(updates).toEqual(["auto"]);
});
