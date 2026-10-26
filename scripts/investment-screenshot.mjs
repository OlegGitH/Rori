import { chromium } from "../web/node_modules/playwright/index.mjs";
import path from "node:path";
const browser = await chromium.launch({ headless: true });
try {
  if (!process.env.JARVIS_E2E_TOKEN) throw new Error("Missing credential");
  const page = await browser.newPage({ viewport: { width: 1440, height: 1100 } });
  await page.goto("http://127.0.0.1:3400/login");
  await page.getByLabel("Personal access token").fill(process.env.JARVIS_E2E_TOKEN);
  await page.getByRole("button", { name: "Open workspace" }).click();
  await page.getByRole("heading", { name: "Research, with a reason." }).waitFor({ timeout: 60000 });
  await page.screenshot({ path: path.resolve("artifacts/investment-lab/board-desktop.png"), fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: path.resolve("artifacts/investment-lab/board-mobile.png"), fullPage: true });
  console.log("Saved desktop and mobile board screenshots.");
} catch {
  console.error("Screenshot capture failed. Check the app, credential and browser installation.");
  process.exitCode = 1;
} finally { await browser.close(); }
