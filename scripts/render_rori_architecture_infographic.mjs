#!/usr/bin/env node
/** Render and check the architecture atlas using the existing web toolchain. */
import { readFile, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const require = createRequire(path.join(root, "web/package.json"));
const sharp = require("sharp");
const { chromium } = require("playwright");
const directory = path.join(root, "docs/assets/architecture");
const manifest = JSON.parse(await readFile(path.join(directory, "manifest.json"), "utf8"));
const source = await readFile(path.join(directory, manifest.poster), "utf8");
const basename = path.join(directory, "rori-architecture-infographic");

const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: manifest.width, height: 1200 }, deviceScaleFactor: 1 });
  await page.setContent(`<html lang="en"><head><meta charset="utf-8"><title>Rori architecture atlas</title><style>html,body{margin:0;padding:0}svg{display:block}*{print-color-adjust:exact;-webkit-print-color-adjust:exact}</style></head><body>${source}</body></html>`);
  await page.evaluate(() => document.fonts.ready);
  const geometry = await page.evaluate(() => {
    const svg = document.querySelector("svg");
    const { width, height } = svg.viewBox.baseVal;
    const issues = [];
    for (const text of svg.querySelectorAll("text")) {
      const box = text.getBBox();
      const transform = text.getCTM();
      const x = box.x + transform.e;
      const y = box.y + transform.f;
      if (x < -1 || y < -1 || x + box.width > width + 1 || y + box.height > height + 1) {
        issues.push({ kind: "canvas overflow", text: text.textContent, x, y, width: box.width });
      }
      const node = text.closest("[data-node]");
      if (node) {
        const bounds = node.querySelector("rect").getBBox();
        if (box.x < bounds.x + 12 || box.x + box.width > bounds.x + bounds.width - 12 || box.y < bounds.y + 8 || box.y + box.height > bounds.y + bounds.height - 8) {
          issues.push({ kind: "node overflow", node: node.dataset.node, text: text.textContent, width: box.width, available: bounds.width - 48 });
        }
      }
    }
    return { texts: svg.querySelectorAll("text").length, nodes: svg.querySelectorAll("[data-node]").length, issues };
  });
  if (geometry.issues.length) throw new Error(JSON.stringify(geometry, null, 2));
  // Browser rendering keeps the raster typography identical to the checked SVG.
  await page.screenshot({ path: `${basename}.png`, fullPage: true });
  await sharp(`${basename}.png`).resize({ width: 960 }).png().toFile(`${basename}-preview.png`);
  await page.pdf({ path: `${basename}.pdf`, width: `${manifest.width}px`, height: `${manifest.height}px`, margin: { top: 0, right: 0, bottom: 0, left: 0 }, printBackground: true, pageRanges: "1" });

  // Focused views also form a printable A3 review packet.
  const pages = await Promise.all(manifest.views.map(async (view) => {
    const svg = await readFile(path.join(directory, view.file), "utf8");
    return `<section>${svg}</section>`;
  }));
  await page.setContent(`<html lang="en"><head><meta charset="utf-8"><title>Rori architecture review views</title><style>@page{size:A3 landscape;margin:12mm}html,body{margin:0}section{break-after:page}section:last-child{break-after:auto}svg{display:block;width:100%;height:auto;max-height:267mm}*{print-color-adjust:exact;-webkit-print-color-adjust:exact}</style></head><body>${pages.join("\n")}</body></html>`);
  await page.pdf({ path: path.join(directory, "rori-architecture-review.pdf"), preferCSSPageSize: true, printBackground: true });
  await writeFile(path.join(directory, "validation.json"), JSON.stringify({ ...geometry, poster: { width: manifest.width, height: manifest.height }, reviewPages: manifest.views.length }, null, 2) + "\n");
  console.log(`Validated ${geometry.nodes} nodes / ${geometry.texts} labels; rendered poster SVG, PNG, PDF and ${manifest.views.length}-page review PDF.`);
} finally {
  await browser.close();
}
