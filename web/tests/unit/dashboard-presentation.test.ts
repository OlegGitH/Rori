import { describe, expect, it } from "vitest";
import { formatEstimatedCost, operationalActivities, rankProjectUsage } from "@/features/dashboard/dashboard-presentation";
import type { ControlPlaneSnapshot } from "@/types/control-plane";

type UsageRow = NonNullable<ControlPlaneSnapshot["projectUsage"]>[number];
const row = (ref: string, tokens: number, cost: number) => ({ project_id: ref, project_ref: ref, project_title: ref, input_tokens: tokens, output_tokens: 0, total_tokens: tokens, estimated_cost_usd: cost, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [] }) as UsageRow;
const event = (action: string) => ({ id: action, time: "", agent: "a", action, resource: "r", policy: "p", risk: 0, mission: "m", severity: "info" }) as ControlPlaneSnapshot["activities"][number];

describe("dashboard presentation", () => {
  it("formats estimated cost to the cent without hiding tiny spend", () => {
    expect(formatEstimatedCost(3.7971)).toBe("$3.80");
    expect(formatEstimatedCost(0.0087)).toBe("<$0.01");
    expect(formatEstimatedCost(0)).toBe("$0.00");
    expect(formatEstimatedCost(Number.NaN)).toBe("$0.00");
  });

  it("ranks projects by estimated cost and separates projects with no usage", () => {
    const { active, idle } = rankProjectUsage([row("PRJ-1", 260811, 0.6161), row("PRJ-2", 0, 0), row("PRJ-4", 668352, 3.7971), row("PRJ-3", 8157, 0.0087)]);
    expect(active.map((item) => item.row.project_ref)).toEqual(["PRJ-4", "PRJ-1", "PRJ-3"]);
    expect(active.map((item) => item.share)).toEqual([86, 14, 0]);
    expect(idle.map((item) => item.project_ref)).toEqual(["PRJ-2"]);
  });

  it("hides heartbeats from the operations stream and counts them", () => {
    const { shown, hiddenHeartbeats } = operationalActivities([event("device.heartbeat"), event("work.created"), event("alien.heartbeat"), event("heartbeat.policy.changed")]);
    expect(shown.map((item) => item.action)).toEqual(["work.created", "heartbeat.policy.changed"]);
    expect(hiddenHeartbeats).toBe(2);
  });
});
