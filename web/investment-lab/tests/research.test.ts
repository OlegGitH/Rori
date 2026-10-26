import { describe, it, expect } from "vitest";
import { riskSize, filterIdeas } from "../src/lib/research";
import type { InvestmentIdea } from "../src/types/investment";
describe("illustrative long-only sizing", () => {
  it("includes fees in planned loss and stays within risk budget", () => {
    expect(riskSize({ capital: 10000, riskPercent: 1, entry: 100, stop: 95, fees: 5 })).toEqual({ shares: 19, capitalUsed: 1900, plannedLoss: 100, riskBudget: 100 });
  });
  it("does not imply leverage when risk budget would permit too many shares", () => {
    expect(riskSize({ capital: 1000, riskPercent: 100, entry: 100, stop: 99, fees: 5 })?.shares).toBe(9);
  });
  it("returns zero affordable shares if costs consume the entire risk budget", () => {
    expect(riskSize({ capital: 100, riskPercent: 1, entry: 10, stop: 9, fees: 5 })).toEqual({ shares: 0, capitalUsed: 0, plannedLoss: 0, riskBudget: 1 });
  });
  it.each([NaN, Infinity, -1, 0, 101])("rejects invalid risk percentages %s", (riskPercent) => {
    expect(riskSize({ capital: 10000, riskPercent, entry: 100, stop: 95, fees: 5 })).toBeNull();
  });
  it("rejects a stop above entry", () => expect(riskSize({ capital: 10000, riskPercent: 1, entry: 100, stop: 101, fees: 0 })).toBeNull());
});
describe("research filters", () => {
  const ideas = [{ title: "Volume expansion", content: { kind: "pattern", universe: "US stocks", hypothesis: "Study volume" } },
    { title: "Allocation", content: { kind: "logic", universe: "Global ETFs", hypothesis: "Compare costs" } }] as InvestmentIdea[];
  it("combines type and case-insensitive market search", () => expect(filterIdeas(ideas, "logic", " ETF ")).toEqual([ideas[1]]));
  it("does not match a different type", () => expect(filterIdeas(ideas, "pattern", "Allocation")).toEqual([]));
  it("returns all for an empty search", () => expect(filterIdeas(ideas, "all", "")).toHaveLength(2));
});
