#!/usr/bin/env node
/** Validate and export the created-projects overview with local dependencies. */
import { readFile, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const require = createRequire(path.join(root, "web/package.json"));
const sharp = require("sharp");
const { chromium } = require("playwright");
const directory = path.join(root, "docs/assets/projects");
const manifest = JSON.parse(await readFile(path.join(directory, "project-inventory.json"), "utf8"));
const source = await readFile(path.join(directory, manifest.poster), "utf8");
const basename = path.join(directory, "rori-projects-overview");
const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: manifest.width, height: manifest.height }, deviceScaleFactor: 1 });
  await page.setContent(`<html lang="en"><head><meta charset="utf-8"><title>Rori created projects</title><style>html,body{margin:0;padding:0}svg{display:block}*{print-color-adjust:exact;-webkit-print-color-adjust:exact}</style></head><body>${source}</body></html>`);
  await page.evaluate(() => document.fonts.ready);
  const validation = await page.evaluate(() => {
    const svg = document.querySelector("svg");
    const bounds = svg.viewBox.baseVal;
    const issues = [];
    for (const element of svg.querySelectorAll("text")) {
      const box = element.getBBox();
      if (box.x < 0 || box.y < 0 || box.x + box.width > bounds.width || box.y + box.height > bounds.height) {
        issues.push({ kind: "canvas overflow", text: element.textContent });
      }
      const node = element.closest("[data-node]");
      if (node) {
        const rect = node.querySelector("rect").getBBox();
        if (box.x < rect.x + 12 || box.x + box.width > rect.x + rect.width - 12 || box.y < rect.y + 10 || box.y + box.height > rect.y + rect.height - 10) {
          issues.push({ kind: "project overflow", project: node.dataset.node, text: element.textContent, width: box.width, available: rect.width - 52 });
        }
      }
    }
    return { projects: svg.querySelectorAll("[data-node]").length, labels: svg.querySelectorAll("text").length, issues };
  });
  if (validation.issues.length || validation.projects !== manifest.created_project_count) throw new Error(JSON.stringify(validation, null, 2));
  await page.screenshot({ path: `${basename}.png`, fullPage: true });
  await sharp(`${basename}.png`).resize({ width: 1400 }).png().toFile(`${basename}-preview.png`);
  await page.pdf({ path: `${basename}.pdf`, width: `${manifest.width}px`, height: `${manifest.height}px`, margin: { top: 0, right: 0, bottom: 0, left: 0 }, printBackground: true, pageRanges: "1" });
  await page.pdf({ path: `${basename}-a3.pdf`, format: "A3", landscape: true, margin: { top: "10mm", right: "10mm", bottom: "10mm", left: "10mm" }, scale: 0.46, printBackground: true, pageRanges: "1" });
  await writeFile(path.join(directory, "validation.json"), JSON.stringify({ ...validation, width: manifest.width, height: manifest.height }, null, 2) + "\n");
  console.log(`Validated ${validation.projects} projects and ${validation.labels} labels; exported PNG and PDF.`);
} finally {
  await browser.close();
}
