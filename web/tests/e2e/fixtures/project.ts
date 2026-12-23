import type { Page } from "@playwright/test";
import type { BackendProject } from "../../../src/services/backend-types";

export const sampleProject: BackendProject = {
  id: "e2e-sample-project", ref: "PRJ-E2E", owner_id: "owner", title: "Atlas Website",
  description: "UI test fixture for separate-app delivery tracking", project_type: "software_delivery",
  status: "active", development_status: "ready", deployment_status: "online", version: "0.1.0",
  repository_url: "", application_url: "http://127.0.0.1:3001", logs_url: "http://127.0.0.1:3001/logs",
  created_at: "2026-10-01T00:00:00Z", updated_at: "2026-10-01T00:00:00Z",
};

/** UI fixtures never seed or modify the operator's database. */
export async function mockProjectPortfolio(page: Page) {
  await page.route("**/api/control-plane/projects", (route) => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({ projects: [sampleProject], objectives: [], runs: [] }),
  }));
  await page.route(`**/api/control-plane/project-board/${sampleProject.id}`, (route) => route.fulfill({
    status: 200, contentType: "application/json",
    body: JSON.stringify({
      project: sampleProject, objectives: [], work: [], runs: [], jobs: [], decisions: [], approvals: [], deviceJobs: [],
      usage: {
        orchestration: { orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [] },
        totals: { input_tokens: 0, output_tokens: 0, total_tokens: 0, estimated_cost_usd: 0, unpriced_input_tokens: 0, unpriced_output_tokens: 0 },
        runs: [], models: [], rate_card: "test fixture", cost_note: "No provider calls in this UI test",
      },
    }),
  }));
}
