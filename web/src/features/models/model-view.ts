import type { Severity } from "@/types/control-plane";
import type { BudgetSettings, ModelPolicyRecord, ModelProfile, ModelStatus } from "@/types/models";

export const roles = ["jarvis", "research", "engineering", "critic"] as const;
export const tiers = ["quick", "standard", "hard"] as const;

export function usd(value: number | null | undefined, digits = 2): string {
  if (value === null || value === undefined) return "Unlimited";
  if (value > 0 && value < 0.01) return `$${value.toFixed(4)}`;
  return `$${value.toFixed(digits)}`;
}

export function statusSeverity(status: ModelStatus): Severity {
  return ({ available: "safe", unknown: "info", degraded: "warning", exhausted: "critical", unavailable: "inactive" } as const)[status];
}

/** Share of a limit spent, 0-100; null when the limit is unlimited. */
export function usage(spent: number, limit: number | null): number | null {
  if (!limit || limit <= 0) return null;
  return Math.min(100, Math.round((spent / limit) * 1000) / 10);
}

export function usageTone(percent: number | null): "blue" | "green" | "amber" | "red" {
  if (percent === null) return "blue";
  return percent >= 100 ? "red" : percent >= 80 ? "amber" : "green";
}

export interface SlotRow { slot: string; role: string; tier: string; primary: string; fallbacks: string[]; explore: string[] }

/** Routing table rows in role then tier order. */
export function slotRows(policy: ModelPolicyRecord | undefined): SlotRow[] {
  if (!policy) return [];
  return roles.flatMap((role) => tiers.flatMap((tier): SlotRow[] => {
    const slot = policy.policy.slots[`${role}/${tier}`];
    return slot ? [{ slot: `${role}/${tier}`, role, tier, primary: slot.routes[0], fallbacks: slot.routes.slice(1), explore: slot.explore ?? [] }] : [];
  }));
}

/** The slots where a route is primary, and its best assessed quality. */
export function profileSummary(profile: ModelProfile, policy: ModelPolicyRecord | undefined) {
  const primaryIn = slotRows(policy).filter((row) => row.primary === profile.reference).map((row) => row.slot);
  const assessments = Object.entries(profile.stats ?? {}).filter(([, a]) => a.eligible);
  const best = assessments.sort(([, a], [, b]) => b.quality - a.quality)[0];
  const scored = Math.max(0, ...assessments.map(([, a]) => a.scored));
  return { primaryIn, bestSlot: best?.[0] ?? null, bestQuality: best?.[1].quality ?? null, scored };
}

/** Parses "provider=amount" lines; returns an error message for invalid input. */
export function parseProviderLimits(text: string): Record<string, number> | string {
  const limits: Record<string, number> = {};
  for (const raw of text.split(/[\n,]/)) {
    const line = raw.trim();
    if (!line) continue;
    const [name, amount] = line.split("=").map((part) => part.trim());
    const value = Number(amount);
    if (!name || !Number.isFinite(value) || value <= 0) return `Invalid provider limit "${line}". Use provider=amount, e.g. anthropic=50.`;
    limits[name] = value;
  }
  return limits;
}

export function formatProviderLimits(limits: Record<string, number>): string {
  return Object.entries(limits).sort(([a], [b]) => a.localeCompare(b)).map(([name, value]) => `${name}=${value}`).join("\n");
}

/** Converts form strings to settings; blank means unlimited. */
export function budgetFromForm(form: { run_usd: string; run_tokens: string; daily_usd: string; monthly_usd: string; providers: string; exploration: string }): BudgetSettings | string {
  const amount = (value: string) => value.trim() === "" ? null : Number(value);
  const settings = { run_usd: amount(form.run_usd), run_tokens: amount(form.run_tokens), daily_usd: amount(form.daily_usd), monthly_usd: amount(form.monthly_usd) };
  for (const [key, value] of Object.entries(settings)) {
    if (value !== null && (!Number.isFinite(value) || value <= 0)) return `${key.replace("_", " ")} must be a positive number or blank for unlimited.`;
  }
  const providers = parseProviderLimits(form.providers);
  if (typeof providers === "string") return providers;
  const exploration = Number(form.exploration) / 100;
  if (!Number.isFinite(exploration) || exploration < 0 || exploration > 0.5) return "Exploration must be between 0 and 50 percent.";
  return { ...settings, run_tokens: settings.run_tokens === null ? null : Math.round(settings.run_tokens), provider_monthly_usd: providers, exploration_rate: exploration };
}
