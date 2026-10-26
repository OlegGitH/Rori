import { defineConfig, devices } from "@playwright/test";
export default defineConfig({
  testDir: "tests/e2e", workers: 1, fullyParallel: false, timeout: 45000, expect: { timeout: 15000 },
  reporter: [["list"], ["json", { outputFile: "../../artifacts/investment-lab/e2e-results.json" }]],
  use: { baseURL: process.env.INVESTMENT_E2E_URL ?? "http://127.0.0.1:3401", trace: "retain-on-failure", screenshot: "only-on-failure", ...devices["Desktop Chrome"] },
});
