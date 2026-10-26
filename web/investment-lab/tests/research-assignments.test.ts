import { describe, expect, it } from "vitest";
import { loadResearchAssignments } from "../src/services/research-assignments";

const task = { id: "task1", ref: "ALT-1", title: "Research", project_id: "project1", work_id: "card1", status: "awaiting_review" };
const json = (value: unknown) => new Response(JSON.stringify(value));
describe("research assignment projection", () => {
  it("exposes only matching project/card work and excludes frozen context and private lease material", async () => {
    const paths: string[] = [];
    const result = await loadResearchAssignments(async (path) => {
      paths.push(path);
      return path === "/v1/alien-tasks" ? json([task, { ...task, id: "foreign", project_id: "project2" }, { ...task, id: "unrelated", work_id: "other" }])
        : json({ task, lease: "private", entries: [{ kind: "checkpoint", payload: { summary: "Not a result" } }, { kind: "report", payload: { summary: "Evidence saved", next_steps: "Review", usage_reported: false, secret: "never expose" } }] });
    }, "project1", ["card1"]);
    expect(paths).toEqual(["/v1/alien-tasks", "/v1/alien-tasks/task1"]);
    expect(result).toEqual({ available: true, assignments: [{ id: "task1", ref: "ALT-1", title: "Research", work_id: "card1", status: "awaiting_review", report: { summary: "Evidence saved", next_steps: "Review", usage_reported: false } }] });
  });
  it("treats an outage differently from a successfully empty queue", async () => {
    expect(await loadResearchAssignments(async () => new Response(null, { status: 503 }), "project1", [])).toEqual({ available: false, assignments: [] });
    expect(await loadResearchAssignments(async () => json([]), "project1", [])).toEqual({ available: true, assignments: [] });
  });
  it("keeps a recorded task but hides a mismatched report and marks partial unavailability", async () => {
    const result = await loadResearchAssignments(async (path) => path === "/v1/alien-tasks" ? json([task]) : json({ task: { ...task, project_id: "foreign" }, entries: [{ kind: "report", payload: { summary: "Foreign report" } }] }), "project1", ["card1"]);
    expect(result.available).toBe(false);
    expect(result.assignments[0].report).toBeNull();
  });
  it("rejects malformed list contracts and unsafe task identifiers", async () => {
    expect((await loadResearchAssignments(async () => json({ tasks: [] }), "project1", ["card1"])).available).toBe(false);
    expect((await loadResearchAssignments(async () => json([{ ...task, id: "../vault" }]), "project1", ["card1"])).assignments).toEqual([]);
  });
  it("does not turn a checkpoint into a completed report", async () => {
    const result = await loadResearchAssignments(async (path) => path === "/v1/alien-tasks" ? json([{ ...task, status: "running" }]) : json({ task, entries: [{ kind: "checkpoint", payload: { summary: "Work in progress" } }] }), "project1", ["card1"]);
    expect(result.assignments[0]).toMatchObject({ status: "running", report: null });
  });
});
