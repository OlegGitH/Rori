import type { ScienceArticle } from "@radar/types/science";
export const disciplines = [
  ["", "All science"], ["physics", "Physics"], ["quantum", "Quantum"], ["space", "Space"], ["biology", "Biology"], ["health", "Health"], ["neuroscience", "Neuroscience"], ["materials", "Materials"], ["chemistry", "Chemistry"], ["energy", "Energy"], ["earth-climate", "Earth & climate"], ["ai", "AI"],
] as const;
export function disciplineLabel(value: string) { return disciplines.find(([key]) => key === value)?.[1] ?? value; }
export function checkedLabel(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? "Check date unavailable" : new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(date) + " UTC"; }
export function latestCheck(items: ScienceArticle[]) { return items.reduce<string | null>((latest, item) => latest === null || Date.parse(item.content.checked_at) > Date.parse(latest) ? item.content.checked_at : latest, null); }
