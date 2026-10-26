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

  it("assigns each guide to a visible category", () => {
    for (const entry of documentationEntries) expect(documentationCategories).toContain(entry.category);
  });
});
