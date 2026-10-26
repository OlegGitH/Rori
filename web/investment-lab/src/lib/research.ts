import type { InvestmentIdea, IdeaKind } from "../types/investment";
export function filterIdeas(ideas: InvestmentIdea[], kind: IdeaKind | "all", query: string) {
  const search = query.trim().toLowerCase();
  return ideas.filter((idea) => (kind === "all" || idea.content.kind === kind) &&
    [idea.title, idea.content.universe, idea.content.hypothesis].join(" ").toLowerCase().includes(search));
}
export interface RiskInputs { capital: number; riskPercent: number; entry: number; stop: number; fees: number }
// Long-only illustrative sizing. Stops are not guaranteed fills. Never submits orders.
export function riskSize(input: RiskInputs) {
  const { capital, riskPercent, entry, stop, fees } = input;
  if (![capital, riskPercent, entry, stop, fees].every(Number.isFinite) || capital <= 0 || entry <= 0 || stop < 0 ||
    stop >= entry || riskPercent <= 0 || riskPercent > 100 || fees < 0) return null;
  const riskBudget = capital * riskPercent / 100;
  const shares = Math.max(0, Math.min(Math.floor((riskBudget - fees) / (entry - stop)), Math.floor((capital - fees) / entry)));
  return { shares, capitalUsed: shares * entry, plannedLoss: shares > 0 ? shares * (entry - stop) + fees : 0, riskBudget };
}
