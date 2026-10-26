import { describe, expect, it } from "vitest";
import { checkedLabel, disciplineLabel, latestCheck, disciplines } from "@radar/features/science/science-model";
import type { ScienceArticle } from "@radar/types/science";
describe("science reading models",()=>{
 it("labels science areas independently from AI",()=>{expect(disciplineLabel("neuroscience")).toBe("Neuroscience");expect(disciplines.length).toBe(12);});
 it("uses UTC for source checks",()=>{expect(checkedLabel("2026-10-04T10:30:00Z")).toContain("10:30 UTC");expect(checkedLabel("invalid")).toBe("Check date unavailable");});
 it("does not invent a check time for empty records",()=>{expect(latestCheck([])).toBeNull();});
 it("finds the latest saved source check",()=>{const items=[{content:{checked_at:"2026-10-04T14:00:00+05:00"}},{content:{checked_at:"2026-10-04T10:00:00Z"}}] as ScienceArticle[];expect(latestCheck(items)).toBe("2026-10-04T10:00:00Z");});
});
