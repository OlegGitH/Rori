import type { Strategy, StrategySetup } from "@lab/types/market";

export type ValidationState = "done" | "open" | "unavailable";
export type ValidationStage = { key: string; label: string; state: ValidationState; detail: string };

export const validationStateLabels: Record<ValidationState, string> = { done: "Done", open: "To do", unavailable: "Not connected" };

// The ladder follows systematic backtesting practice: a strategy earns trust by
// surviving pessimistic tests, not by a persuasive description. The Lab has no
// backtest, stress or paper-trading engine, so those stages are never shown done.
export function validationLadder(strategy: Strategy, setup?: StrategySetup): ValidationStage[] {
  const observable = strategy.status === "observable";
  const rulesSaved = observable || !!setup?.rules;
  return [
    { key: "hypothesis", label: "Hypothesis", state: "done", detail: "The edge is stated in one sentence." },
    { key: "rules", label: "Exact rules", state: rulesSaved ? "done" : "open", detail: observable ? "Its disclosed daily conditions are calculated from saved prices." : rulesSaved ? "Your saved entry, exit, sizing and invalidation rules." : "Entry, exit, sizing and invalidation still need exact, discretion-free rules." },
    { key: "backtest", label: "Backtest", state: "unavailable", detail: "A pass needs at least 5 years across market regimes, 30 or more trades (100+ preferred) and commissions plus slippage." },
    { key: "stress", label: "Stress test", state: "unavailable", detail: "Varying each parameter by 25–50% should leave a stable plateau, and 1.5–2× slippage should keep expectancy positive." },
    { key: "out-of-sample", label: "Out-of-sample", state: "unavailable", detail: "Walk-forward results should keep at least half of the in-sample performance without re-optimizing." },
    { key: "paper", label: "Paper test", state: "unavailable", detail: "Forward testing without capital. Live trading remains a separately approved capability." },
  ];
}

export function validationSummary(stages: ValidationStage[]): string {
  const done = stages.filter((stage) => stage.state === "done").length;
  const backtested = stages.some((stage) => stage.key === "backtest" && stage.state === "done");
  return `${done} of ${stages.length} validation stages${backtested ? "" : " · not backtested"}`;
}
