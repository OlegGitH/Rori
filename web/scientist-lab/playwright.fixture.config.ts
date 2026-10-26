import { defineConfig, devices } from "@playwright/test";
export default defineConfig({
  testDir: "./tests/fixture", workers: 1, timeout: 60000, expect: { timeout: 20000 },
  webServer: { command: "node tests/fixture/server.mjs", url: "http://127.0.0.1:3610/login", reuseExistingServer: false, timeout: 90000 },
  use: { baseURL: "http://127.0.0.1:3610", ...devices["Desktop Chrome"] },
  reporter: "list",
});
