import { describe, expect, it } from "vitest";
import { validationLadder, validationSummary } from "../src/services/strategy-validation";
import type { Strategy, StrategySetup } from "../src/types/market";

const strategy = (status: Strategy["status"]): Strategy => ({ id: "s", name: "Test", family: "Trend", status, logic: "Logic", requirements: "Data", risk: "Risk" });
const rules = { source: "user", universe: "US", timeframe: "1d", entry: "e", exit: "x", sizing: "1%", invalidation: "i" };

describe("strategy validation ladder", () => {
  it("credits calculated daily conditions as exact rules but never claims a backtest", () => {
    const stages = validationLadder(strategy("observable"));
    expect(stages.map((s) => s.state)).toEqual(["done", "done", "unavailable", "unavailable", "unavailable", "unavailable"]);
    expect(validationSummary(stages)).toBe("2 of 6 validation stages · not backtested");
  });

  it("asks for exact rules until the user saves them", () => {
    expect(validationLadder(strategy("needs_rules"))[1].state).toBe("open");
    const setup: StrategySetup = { id: "1", ref: "STR-1", strategy_id: "s", models: {}, rules, created_at: "" };
    expect(validationLadder(strategy("needs_rules"), setup)[1].state).toBe("done");
  });

  it("states the backtest gates a strategy must pass", () => {
    const backtest = validationLadder(strategy("research")).find((s) => s.key === "backtest");
    expect(backtest?.detail).toContain("5 years");
    expect(backtest?.detail).toContain("30 or more trades");
  });
});
