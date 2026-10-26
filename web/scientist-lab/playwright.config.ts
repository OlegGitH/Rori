import {defineConfig,devices} from "@playwright/test";
export default defineConfig({testDir:"./tests/e2e",workers:1,timeout:90000,expect:{timeout:30000},use:{baseURL:process.env.SCIENCE_E2E_URL??"http://127.0.0.1:3600",...devices["Desktop Chrome"],trace:"retain-on-failure"},reporter:[["list"],["html",{outputFolder:"../../artifacts/citizen-scientist-lab-20261018/browser-report",open:"never"}]]});
