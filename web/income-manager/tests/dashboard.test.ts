import { describe, expect, it } from "vitest";
import { activeRuns, draftsToReview, estimatedCost, pipeline } from "@income/lib/dashboard";
import type { Board, IncomeWork } from "@income/types";

const work = (opportunity_id: string, kind: IncomeWork["kind"], status: string, answer = "") => ({ id: `${opportunity_id}-${kind}-${status}`, ref: "", title: "", kind, opportunity_id, run_id: "", status, answer, error: "", created_at: "" });
const board = (items: IncomeWork[]) => ({ opportunities: ["a", "b", "c", "d"].map((id) => ({ id })), work: items }) as unknown as Board;

describe("income validation pipeline", () => {
  it("places each opportunity at the furthest stage its saved work proves", () => {
    const stages = pipeline(board([work("a", "research", "completed", "draft"), work("b", "research", "running"), work("c", "research", "completed", "draft"), work("c", "implementation", "not_started")]));
    expect(stages.map((s) => [s.key, s.count])).toEqual([["hypothesis", 2], ["researched", 1], ["building", 1]]);
  });

  it("counts completed drafts with content and active runs separately", () => {
    const items = [work("a", "research", "completed", "draft"), work("b", "research", "completed", " "), work("c", "research", "waiting_provider")];
    expect(draftsToReview(board(items))).toBe(1);
    expect(activeRuns(board(items))).toBe(1);
  });

  it("shows estimated cost to the cent", () => {
    expect(estimatedCost(0.0206)).toBe("$0.02");
    expect(estimatedCost(0.004)).toBe("<$0.01");
    expect(estimatedCost(0)).toBe("$0.00");
  });
});
