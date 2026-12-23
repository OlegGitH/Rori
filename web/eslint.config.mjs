import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  // Lint source only: skip build output, generated files and test artifacts.
  globalIgnores(["**/.next*/**", "**/next-env.d.ts", "**/test-results/**", "**/out/**", "**/coverage/**", "**/playwright-report*/**"]),
]);
