import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  // Every project keeps versioned Next build directories. Lint source in all
  // projects while excluding generated bundles and test artifacts uniformly.
  globalIgnores(["**/.next*/**", "plugin-studio/build/**", "**/next-env.d.ts", "**/test-results/**", "**/out/**", "**/coverage/**", "**/playwright-report*/**"]),
  {
    // These are independent static/React applications, without Next routing.
    // Keep their TS/React checks; Next Link navigation rules do not apply.
    files: ["plugin-studio/**/*.{ts,tsx,js,mjs}", "fly-brain/**/*.{js,mjs}", "inbox/**/*.{js,mjs}"],
    rules: {
      "@next/next/no-html-link-for-pages": "off",
      "@next/next/no-location-assign-relative-destination": "off",
    },
  },
]);
