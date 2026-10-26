import { defineConfig } from "vitest/config";
import { fileURLToPath } from "node:url";
export default defineConfig({resolve:{alias:{"@studio":fileURLToPath(new URL("./src",import.meta.url))}},test:{environment:"node",include:["tests/**/*.test.ts"]}});
