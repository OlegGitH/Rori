import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  test: {
    environment: "node",
    include: ["tests/unit/**/*.test.{ts,tsx}"],
    // Rendered jsdom pages run under v8 instrumentation in parallel workers; a file's
    // first render can pass the 5 s default. This bounds hangs, not coverage.
    testTimeout: 15_000,
    coverage: {
      provider: "v8",
      reporter: ["text", "json-summary"],
      include: ["src/services/**/*.ts", "src/features/**/*.{ts,tsx}", "src/hooks/**/*.{ts,tsx}", "src/stores/**/*.ts", "src/lib/**/*.ts"],
      thresholds: { statements: 75, branches: 75, functions: 70 },
    },
  },
});
