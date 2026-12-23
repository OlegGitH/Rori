import { readFile, readdir, writeFile } from "node:fs/promises";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..");
const docsDirectory = path.join(root, "docs");
const output = path.join(root, "web", "src", "content", "documentation.generated.json");

function slugFor(file) {
  if (file === "README.md") return "overview";
  return file.replace(/\.md$/i, "");
}

function headingId(value) {
  return value
    .toLowerCase()
    .replace(/[`*_]/g, "")
    .replace(/[^a-z0-9\s-]/g, "")
    .trim()
    .replace(/\s+/g, "-");
}

const files = (await readdir(docsDirectory))
  .filter((file) => file.endsWith(".md"))
  .sort();

const documents = {};
for (const file of files) {
  const content = await readFile(path.join(docsDirectory, file), "utf8");
  const headings = [...content.matchAll(/^(#{2,3})\s+(.+)$/gm)].map((match) => ({
    depth: match[1].length,
    title: match[2].replace(/[`*_]/g, "").trim(),
    id: headingId(match[2]),
  }));
  documents[slugFor(file)] = {
    source: file,
    content,
    headings,
    words: content.trim().split(/\s+/).length,
  };
}

// The console shows the same diagrams as the README.
const diagrams = ["architecture.svg", "how-it-works.svg"];
const stale = [];
for (const file of diagrams) {
  const source = await readFile(path.join(docsDirectory, "assets", "readme", file));
  const target = path.join(root, "web", "public", "architecture", file);
  if (process.argv.includes("--check")) {
    const current = await readFile(target).catch(() => Buffer.alloc(0));
    if (!current.equals(source)) stale.push(file);
  } else {
    await writeFile(target, source);
  }
}

const serialized = `${JSON.stringify(documents, null, 2)}\n`;
if (process.argv.includes("--check")) {
  const current = await readFile(output, "utf8").catch(() => "");
  if (current !== serialized || stale.length > 0) {
    console.error("Website documentation is stale. Run: node scripts/sync-web-docs.mjs");
    process.exit(1);
  }
  console.log(`Website documentation is current (${files.length} documents).`);
} else {
  await writeFile(output, serialized);
  console.log(`Synced ${files.length} documents to ${path.relative(root, output)}.`);
}
