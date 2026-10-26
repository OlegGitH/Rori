import { describe, expect, it } from "vitest";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
const script = fileURLToPath(new URL("../../scripts/start.mjs", import.meta.url));
describe("standalone startup", () => {
  for (const dist of [".next", ".next-build", ".next-build-release"]) {
    it(`starts ${dist} with matching static assets and only allowed file settings`, () => {
      const root = mkdtempSync(path.join(tmpdir(), "science-start-"));
      try {
        const app = path.join(root, dist, "standalone/scientist-lab");
        mkdirSync(app, { recursive: true });
        mkdirSync(path.join(root, dist, "static"), { recursive: true });
        mkdirSync(path.join(root, "public"));
        writeFileSync(path.join(root, dist, "static/fixture.txt"), "fixture");
        writeFileSync(path.join(root, "public/fixture.txt"), "fixture");
        writeFileSync(path.join(root, ".env.local"), "JARVIS_API_URL=http://127.0.0.1:9999\nSCIENCE_PROJECT_ID=fixture-project\nINJECTED_FILE_ONLY=must-not-load\n");
        writeFileSync(path.join(app, "server.js"), `const fs=require('node:fs');process.stdout.write(JSON.stringify({static:fs.existsSync('${dist}/static/fixture.txt'),public:fs.existsSync('public/fixture.txt'),api:process.env.JARVIS_API_URL,project:process.env.SCIENCE_PROJECT_ID,injected:process.env.INJECTED_FILE_ONLY,host:process.env.HOSTNAME,port:process.env.PORT}));`);
        const env = { ...process.env };
        for (const key of ["SCIENCE_BUILD", "SCIENCE_BUILD_DIR", "JARVIS_API_URL", "SCIENCE_PROJECT_ID", "INJECTED_FILE_ONLY", "HOSTNAME", "PORT"]) delete env[key];
        if (dist === ".next-build") env.SCIENCE_BUILD = "1";
        if (dist === ".next-build-release") { env.SCIENCE_BUILD_DIR = dist; env.SCIENCE_BUILD = "1"; }
        const result = spawnSync(process.execPath, [script], { cwd: root, env, encoding: "utf8", timeout: 10000 });
        expect(result.status, result.stderr).toBe(0);
        expect(JSON.parse(result.stdout)).toEqual({ static: true, public: true, api: "http://127.0.0.1:9999", project: "fixture-project", host: "127.0.0.1", port: "3600" });
      } finally { rmSync(root, { recursive: true, force: true }); }
    });
  }
});
