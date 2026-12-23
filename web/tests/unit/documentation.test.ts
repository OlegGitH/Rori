import { describe, expect, it } from "vitest";
import documents from "@/content/documentation.generated.json";
import { documentationCategories, documentationEntries, documentationEntry } from "@/content/documentation-catalog";

describe("website documentation", () => {
  it("publishes every catalog entry with synchronized content", () => {
    const slugs = documentationEntries.map((entry) => entry.slug);
    expect(new Set(slugs).size).toBe(slugs.length);
    expect(Object.keys(documents).sort()).toEqual([...slugs].sort());
    for (const entry of documentationEntries) {
      const article = documents[entry.slug as keyof typeof documents];
      expect(article.content).toMatch(/^# /);
      expect(article.words).toBeGreaterThan(20);
      expect(documentationEntry(entry.slug)).toEqual(entry);
    }
  });

  it("resolves every documentation link in the console to a published guide and section", () => {
    const sources = import.meta.glob("../../src/**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
    const links = Object.entries(sources).flatMap(([file, text]) => [...text.matchAll(/["'](\/docs\/[a-z][a-z-]*(?:#[a-z0-9-]+)?)["']/g)].map((match) => ({ file, href: match[1] })));
    expect(links.length).toBeGreaterThan(10);
    for (const { file, href } of links) {
      const [slug, section] = href.replace("/docs/", "").split("#");
      const article = documents[slug as keyof typeof documents];
      expect(article, `${file} links to ${href}`).toBeDefined();
      if (section) expect(article.headings.map((heading) => heading.id), `${file} links to ${href}`).toContain(section);
    }
  });

  it("assigns each guide to a visible category", () => {
    for (const entry of documentationEntries) expect(documentationCategories).toContain(entry.category);
  });
});
