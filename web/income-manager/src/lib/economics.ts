import type { IncomeContent } from "../types";
export const money = (amount: number) => new Intl.NumberFormat("pl-PL", { style: "currency", currency: "PLN", maximumFractionDigits: 0 }).format(amount);
export function scenarios(content: IncomeContent) {
  return {
    revenueLow: content.units_low * content.price_pln,
    revenueHigh: content.units_high * content.price_pln,
    contributionLow: content.units_low * content.price_pln - content.monthly_cost_pln,
    contributionHigh: content.units_high * content.price_pln - content.monthly_cost_pln,
    breakEvenUnits: content.price_pln > 0 ? Math.ceil(content.monthly_cost_pln / content.price_pln) : null,
    noSaleLoss: -content.monthly_cost_pln - content.startup_cost_pln,
  };
}
export function workLabel(status: string) {
  if (status === "completed") return "Draft ready";
  if (status === "waiting_provider") return "Waiting for provider";
  if (status === "not_started") return "Task saved · not started";
  if (status === "running") return "Agent working";
  return status.replaceAll("_", " ");
}
