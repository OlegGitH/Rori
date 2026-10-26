import type { Board } from "../types";

export type Stage = { key: "hypothesis" | "researched" | "building"; label: string; count: number };

const activeStatuses = new Set(["queued", "running", "waiting_provider", "cancel_requested"]);

// Each opportunity sits at the furthest stage its saved work proves: an
// implementation task means building, a completed research draft means
// researched, anything else is still a hypothesis. Earning needs a revenue
// connection, which does not exist, so it is never inferred from scenarios.
export function pipeline(board: Board): Stage[] {
  const stageOf = (id: string) => {
    const work = board.work.filter((item) => item.opportunity_id === id);
    if (work.some((item) => item.kind === "implementation")) return "building";
    if (work.some((item) => item.kind === "research" && item.status === "completed")) return "researched";
    return "hypothesis";
  };
  const counts = { hypothesis: 0, researched: 0, building: 0 };
  for (const opportunity of board.opportunities) counts[stageOf(opportunity.id)]++;
  return [
    { key: "hypothesis", label: "Hypotheses", count: counts.hypothesis },
    { key: "researched", label: "Researched", count: counts.researched },
    { key: "building", label: "Building", count: counts.building },
  ];
}

// Completed agent drafts are the next decision the owner has to make.
export function draftsToReview(board: Board) {
  return board.work.filter((item) => item.status === "completed" && item.answer.trim() !== "").length;
}

export function activeRuns(board: Board) {
  return board.work.filter((item) => activeStatuses.has(item.status)).length;
}

const usd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 });
// An estimate is shown to the cent; a tiny non-zero cost stays visible.
export function estimatedCost(value: number) {
  if (!Number.isFinite(value) || value <= 0) return "$0.00";
  return value < 0.01 ? "<$0.01" : usd.format(value);
}
