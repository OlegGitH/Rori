import { describe, expect, it } from "vitest";
import { budgetFromForm, formatProviderLimits, parseProviderLimits, profileSummary, slotRows, statusSeverity, usage, usageTone, usd } from "@/features/models/model-view";
import type { ModelPolicyRecord, ModelProfile } from "@/types/models";

const policy: ModelPolicyRecord = { version: 3, digest: "d", created_at: "2026-10-01T00:00:00Z", policy: { slots: {
  "engineering/hard": { routes: ["anthropic::sonnet", "openai::terra"] },
  "jarvis/quick": { routes: ["openai::luna", "anthropic::sonnet"], explore: ["google-gemini::flash"] },
} } };

describe("model steward view", () => {
  it("orders routing rows by role then tier", () => {
    expect(slotRows(policy).map((row) => row.slot)).toEqual(["jarvis/quick", "engineering/hard"]);
    expect(slotRows(policy)[0]).toMatchObject({ primary: "openai::luna", fallbacks: ["anthropic::sonnet"], explore: ["google-gemini::flash"] });
    expect(slotRows(undefined)).toEqual([]);
  });

  it("summarizes where a model leads and its best eligible quality", () => {
    const profile = { reference: "anthropic::sonnet", stats: {
      "engineering/hard": { reference: "anthropic::sonnet", quality: 8.4, scored: 12, eligible: true },
      "jarvis/quick": { reference: "anthropic::sonnet", quality: 9.9, scored: 0, eligible: false },
    } } as unknown as ModelProfile;
    expect(profileSummary(profile, policy)).toEqual({ primaryIn: ["engineering/hard"], bestSlot: "engineering/hard", bestQuality: 8.4, scored: 12 });
  });

  it("formats money, usage, and status", () => {
    expect(usd(null)).toBe("Unlimited");
    expect(usd(0.0042)).toBe("$0.0042");
    expect(usd(12.5)).toBe("$12.50");
    expect(usage(8, 10)).toBe(80);
    expect(usage(30, 10)).toBe(100);
    expect(usage(5, null)).toBeNull();
    expect([usageTone(50), usageTone(85), usageTone(100), usageTone(null)]).toEqual(["green", "amber", "red", "blue"]);
    expect(statusSeverity("exhausted")).toBe("critical");
  });

  it("parses and validates budget forms; blank means unlimited", () => {
    expect(parseProviderLimits("anthropic=50\nopenai = 100")).toEqual({ anthropic: 50, openai: 100 });
    expect(parseProviderLimits("anthropic")).toMatch(/Invalid provider limit/);
    expect(formatProviderLimits({ openai: 100, anthropic: 50 })).toBe("anthropic=50\nopenai=100");
    expect(budgetFromForm({ run_usd: "2", run_tokens: "", daily_usd: "25", monthly_usd: "", providers: "anthropic=50", exploration: "10" }))
      .toEqual({ run_usd: 2, run_tokens: null, daily_usd: 25, monthly_usd: null, provider_monthly_usd: { anthropic: 50 }, exploration_rate: 0.1 });
    expect(budgetFromForm({ run_usd: "-1", run_tokens: "", daily_usd: "", monthly_usd: "", providers: "", exploration: "10" })).toMatch(/positive/);
    expect(budgetFromForm({ run_usd: "", run_tokens: "", daily_usd: "", monthly_usd: "", providers: "", exploration: "70" })).toMatch(/Exploration/);
  });
});
