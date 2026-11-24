import { expect, test, type Page } from "./fixtures/paced";
import { mockRadarPortfolio } from "./fixtures/project";

const token = process.env.RORI_E2E_TOKEN;

async function signIn(page: Page) {
  if (!token) throw new Error("RORI_E2E_TOKEN is required");
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill(token);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  const skip = page.getByRole("button", { name: "Skip tour" });
  if (await skip.isVisible().catch(() => false)) await skip.click();
}

test("protects the console and creates a secure browser session", async ({ page, context }) => {
  await page.goto("/dashboard");
  await expect(page).toHaveURL(/\/login\?returnTo=%2Fdashboard$/);
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Command Center", exact: true })).toBeVisible();
  // Observations describe checks, without promising execution success.
  await expect(page.getByRole("heading", { level: 2, name: /^(Readiness checks passed|\d+ items? needs? attention|Setup blocked)/ })).toBeVisible();
  const cookie = (await context.cookies()).find((item) => item.name === "jarvis_access");
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: "Strict" });
});

test("rejects an invalid access token", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel(/Personal access token|Temporary local password/).fill("wrong-token");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert").filter({ hasText: /Incorrect local password\.|Invalid(?:, expired, or revoked)? access token/ })).toBeVisible();
  await expect(page).toHaveURL(/\/login$/);
});

test("renders computer provisioning guidance for every target platform", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto("/devices");
  await expect(page.getByRole("heading", { name: "Computer Agents", exact: true })).toBeVisible();
  await expect(page.getByText("macOS", { exact: true })).toBeVisible();
  await expect(page.getByText("Linux", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Windows", exact: true })).toBeVisible();
  await expect(page.getByText("Provision a computer", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Create and download agent", exact: true })).toBeVisible();
  expect(await page.locator("main").evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
});

test("navigates core security and observability workspaces without hydration errors", async ({ page }) => {
  const hydrationErrors: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error" && /hydration|server rendered html/i.test(message.text())) hydrationErrors.push(message.text());
  });
  await signIn(page);
  for (const [path, title] of [
    ["/agents", "Agent Fleet"],
    ["/authority", "Authority"],
    ["/security", "Security Center"],
    ["/replay", "Agent Black Box / Replay"],
    ["/settings/vault", "Provider Credential Vault"],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: title })).toBeVisible();
  }
  expect(hydrationErrors).toEqual([]);
});

test("renders governance, trust, resources, coordination, and system workspaces", async ({ page }) => {
  await signIn(page);
  for (const [path, title] of [
    ["/portfolio", "Project Portfolio"],
    ["/projects", "Projects"],
    ["/users", "Users & Access"],
    ["/delegation", "Delegation"],
    ["/approvals", "Human Approval Center"],
    ["/evidence", "Evidence Explorer"],
    ["/decisions", "Decisions"],
    ["/audit", "Audit Events & Signed Device Receipts"],
    ["/security/memory", "Memory Firewall"],
    ["/mcp", "MCP Security"],
    ["/swarm", "Swarm Detector"],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
    await expect(page.locator("body")).not.toContainText("Application error");
  }
});

test("tests an encrypted provider credential with an editable model", async ({ page }) => {
  await signIn(page);
  await page.route(/\/api\/control-plane\/vault\/credentials(?:\/[^/]+\/test)?(?:\?.*)?$/, async (route) => {
    const request = route.request();
    if (request.method() === "POST" && request.url().endsWith("/test")) {
      const body = request.postDataJSON() as { model: string };
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({
        provider: "google-gemini", model: body.model, status: "connected", latency_ms: 214, checked_at: "2026-09-25T21:00:00Z",
      }) });
      return;
    }
    if (request.method() === "GET" && new URL(request.url()).pathname.endsWith("/vault/credentials")) {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify([{
        id: "credential-gemini", provider: "google-gemini", label: "Primary", base_url: "", last_four: "TEST", status: "active",
        key_version: 1, created_at: "2026-09-25T20:00:00Z", updated_at: "2026-09-25T20:00:00Z", last_used_at: null,
      }]) });
      return;
    }
    await route.continue();
  });
  await page.goto("/settings/vault");
  const row = page.getByRole("row").filter({ hasText: "Google Gemini" });
  await row.getByRole("button", { name: "Test", exact: true }).click();
  const model = row.getByLabel("Test model for Primary");
  await expect(model).toHaveValue("gemini-3.5-flash-lite");
  await model.fill("gemini-3-flash-preview");
  await row.getByRole("button", { name: "Run test", exact: true }).click();
  await expect(row.getByText("Connected", { exact: true })).toBeVisible();
  await expect(row.getByText("gemini-3-flash-preview · 214 ms", { exact: true })).toBeVisible();
});

test("switches projects in the operations rail and exposes durable delivery links", async ({ page }) => {
  await mockRadarPortfolio(page);
  await signIn(page);
  await page.goto("/portfolio");
  await expect(page.getByRole("heading", { name: "Project Portfolio", exact: true })).toBeVisible();
  const switcher = page.getByRole("complementary", { name: "Project switcher" });
  await expect(switcher.getByRole("button", { name: /World Future Radar/ })).toBeVisible();
  await switcher.getByRole("button", { name: /World Future Radar/ }).click();
  await expect(page.getByRole("heading", { name: "World Future Radar", exact: true })).toBeVisible();
  await expect(page.getByText("Development", { exact: true })).toBeVisible();
  await expect(page.getByText("Deployment", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: /Resources.*configured/ }).click();
  await expect(page.getByRole("link", { name: /Website/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Logs/ })).toBeVisible();
  await expect(page.getByText("Repository not configured", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Edit operations", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Edit project operations", exact: true })).toBeVisible();
  await expect(page.getByLabel("Version", { exact: true })).toHaveValue("0.1.0");
});

test("keeps the project status board contained and operable on mobile", async ({ page }) => {
  await mockRadarPortfolio(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  await page.goto("/portfolio");
  const switcher = page.getByRole("complementary", { name: "Project switcher" });
  await switcher.getByRole("button", { name: /World Future Radar/ }).click();
  await page.getByRole("link", { name: "Open status board", exact: true }).click();
  await expect(page.getByRole("heading", { name: /World Future Radar/ })).toBeVisible();
  await expect(page.getByLabel("Filter project work", { exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Planned", exact: true })).toBeVisible();
  expect(await page.locator("main").evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
});

test("lists one sidebar entry per area and opens related pages as tabs", async ({ page }) => {
  await signIn(page);
  const navigation = page.getByRole("navigation", { name: "Control plane modules" });
  for (const group of ["Work", "Agents", "Trust & security", "Observe", "Settings"]) await expect(navigation.getByRole("heading", { name: group, exact: true })).toBeVisible();
  await expect(navigation.getByRole("link", { name: "Quarantine", exact: true })).toHaveCount(0);
  await navigation.getByRole("link", { name: "Security", exact: true }).click();
  const tabs = page.getByRole("navigation", { name: "Security pages" });
  await expect(tabs.getByRole("link", { name: "Overview", exact: true })).toHaveAttribute("aria-current", "page");
  await tabs.getByRole("link", { name: "Quarantine", exact: true }).click();
  await expect(page).toHaveURL(/\/security\/quarantine$/);
  await expect(navigation.getByRole("link", { name: "Security", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("heading", { name: "Quarantine", exact: true })).toBeVisible();
});

test("sends retired pages to the page that now holds their content", async ({ page }) => {
  await signIn(page);
  for (const [from, to] of [["/passports", "/agents"], ["/reputation", "/missions"], ["/policies", "/approvals"], ["/epistemic", "/evidence"], ["/network", "/topology"]] as const) {
    await page.goto(from);
    await expect(page).toHaveURL(new RegExp(`${to}$`));
  }
});

test("approves an exact durable command proposal through the authenticated API", async ({ page }) => {
  let pending = true;
  const snapshot = () => ({
    backendStatus: "healthy", fetchedAt: "2026-09-20T12:00:00.000Z",
    agents: [], missions: [], activities: [], certificates: [], devices: [], deviceJobs: [],
    records: { projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [], evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [] },
    totals: { sessions: 0, runs: 0, jobs: 0, decisions: 0, results: 0, evidence: 0, artifacts: 0, devices: 1, deviceJobs: 0 },
    approvals: pending ? [{
      id: "APR-901", recordId: "approval-901", agent: "owner", mission: "Device control", action: "command.run",
      reason: "Run an allowlisted executable", target: "device:device-901", risk: 72, blastRadius: "One registered computer",
      sensitivity: "Local workspace", impact: "Starts a durable device job after approval", reversible: false,
      confidence: 100, evidence: 1, status: "pending", policy: "POL-DEVICE-COMMAND-01", proposalHash: "0123456789abcdef".repeat(4),
    }] : [],
  });
  await page.route("**/api/control-plane/snapshot", async (route) => {
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(snapshot()) });
  });
  await page.route("**/api/control-plane/approvals/approval-901/approve", async (route) => {
    expect(route.request().method()).toBe("POST");
    pending = false;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: "approval-901", status: "approved", device_job_id: "job-901" }) });
  });

  await signIn(page);
  await page.goto("/approvals");
  await expect(page.getByText("APR-901", { exact: true })).toBeVisible();
  await expect(page.getByText("POL-DEVICE-COMMAND-01", { exact: true })).toBeVisible();
  await expect(page.getByText("0123456789abcdef…", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Approve once", exact: true }).click();
  await expect(page.getByText("No pending approval requests", { exact: true })).toBeVisible();
});

test("renders every operations-platform module from its backend", async ({ page }) => {
  // This smoke journey visits 19 routes; each assertion retains its own 8-second limit.
  test.setTimeout(90_000);
  await signIn(page);
  for (const [path, title] of [
    ["/topology", "Topology"], ["/autonomy", "Autonomy"], ["/agent-court", "Agent Court"],
    ["/security/threats", "Threats"], ["/security/incidents", "Incidents"], ["/security/quarantine", "Quarantine"],
    ["/security/tools", "Tool Security"], ["/security/supply-chain", "Supply Chain"], ["/social-graph", "Social Graph"],
    ["/icn", "ICN Fabric"], ["/tools", "Tool Registry"], ["/data", "Data"], ["/network-access", "Network Access"],
    ["/chaos", "Chaos"], ["/digital-twin", "Digital Twin"], ["/red-team", "Red Team"], ["/simulations", "Simulations"],
    ["/integrations", "Integrations"], ["/settings", "Settings"],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
    await expect(page.locator("body")).not.toContainText("Planned module");
    await expect(page.locator("body")).not.toContainText("Demonstration data");
  }
});

test("presents searchable product documentation inside the console", async ({ page }) => {
  await signIn(page);
  await page.goto("/docs");
  await expect(page.getByRole("heading", { name: "Operate autonomous agents with clear authority and evidence." })).toBeVisible();
  await expect(page.getByText("Operational", { exact: true })).toBeVisible();
  await page.getByLabel("Search documentation").fill("computer agent macOS");
  await expect(page.getByRole("link", { name: /Computer Agent Platform Guide/ })).toBeVisible();
  await page.getByRole("link", { name: /Computer Agent Platform Guide/ }).click();
  await expect(page).toHaveURL(/\/docs\/computer-agents$/);
  await expect(page.getByRole("heading", { name: "Computer Agent Platform Guide", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Support matrix", exact: true })).toBeVisible();
  await expect(page.getByText("macOS", { exact: true }).first()).toBeVisible();
  await page.goto("/docs");
  await page.getByLabel("Search documentation").fill("architecture mind map cloud");
  await page.getByRole("link", { name: /Architecture design overview/ }).click();
  await expect(page).toHaveURL(/\/docs\/architecture-design$/);
  await expect(page.getByRole("heading", { name: "Architecture design overview", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Product mind map", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Target cloud architecture", exact: true })).toBeVisible();
});

test("serves the rendered architecture atlas as viewable PNG images", async ({ page }) => {
  await signIn(page);
  await page.goto("/docs/architecture-design");
  await page.getByRole("link", { name: "View rendered atlas", exact: true }).click();
  await expect(page).toHaveURL(/\/architecture$/);
  await expect(page.getByRole("heading", { name: "Rori Architecture Gallery", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Live architecture map", exact: true })).toBeVisible();
  await expect(page.locator('[data-module-status="derived"]')).toBeVisible();
  await page.getByRole("button", { name: "Execution", exact: true }).click();
  await page.getByText("Temporal workflows", { exact: true }).click();
  await expect(page.getByRole("heading", { name: "Temporal workflows", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Pause traffic", exact: true }).click();
  await expect(page.getByRole("button", { name: "Animate traffic", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Full Rori system architecture", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Scalable deployment path", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Operational system architecture", exact: true })).toBeVisible();
  const completeResponse = await page.request.get("/architecture/jarvis-full-architecture.png");
  expect(completeResponse.ok()).toBe(true);
  expect(completeResponse.headers()["content-type"]).toBe("image/png");
  expect((await completeResponse.body()).byteLength).toBeGreaterThan(250_000);
  const deploymentResponse = await page.request.get("/architecture/11-scalable-deployment-path.svg");
  expect(deploymentResponse.ok()).toBe(true);
  expect(deploymentResponse.headers()["content-type"]).toContain("image/svg+xml");
  const imageResponse = await page.request.get("/architecture/02-system-architecture.png");
  expect(imageResponse.ok()).toBe(true);
  expect(imageResponse.headers()["content-type"]).toBe("image/png");
  expect((await imageResponse.body()).byteLength).toBeGreaterThan(100_000);
  await page.getByRole("button", { name: "Open Operational system architecture full screen", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Operational system architecture", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Close image viewer", exact: true }).click();
  await expect(page.getByRole("dialog")).not.toBeVisible();
});

test("searches modules and signs out the browser session", async ({ page, context }) => {
  await signIn(page);
  await page.getByRole("button", { name: /Search modules and agents/i }).click();
  await page.getByPlaceholder("Search modules and agents…").fill("quarantine");
  await page.getByRole("dialog", { name: "Search" }).getByRole("link", { name: /^Quarantine/ }).click();
  await expect(page).toHaveURL(/\/security\/quarantine$/);
  await expect(page.getByRole("heading", { name: "Quarantine", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login$/);
  expect((await context.cookies()).find((cookie) => cookie.name === "jarvis_access")).toBeUndefined();
});
