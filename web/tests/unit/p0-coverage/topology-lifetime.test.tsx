// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render } from "@testing-library/react";
import type { Agent } from "@/types/control-plane";
import { TopologyGraph } from "@/components/visuals/topology-graph";
const flow = vi.hoisted(() => ({ props: { nodes: [] as Array<{ id: string; data: { label: string; detail: string } }>, edges: [] as Array<{ animated?: boolean }> } }));
vi.mock("@xyflow/react", () => ({
  ReactFlow: (props: typeof flow.props) => { flow.props = props; return <div>Flow fixture</div>; },
  Background: () => null, Controls: () => null, Handle: () => null, Position: { Top: "top", Bottom: "bottom" },
}));
const agent = { id: "research", name: "Research", status: "idle", type: "Research" } as Agent;
beforeEach(() => { vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} }); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("topology measurement lifetime", () => {
  // React Flow resets measured dimensions when a controlled node object changes.
  // Dashboard polling/layout renders must not reset unchanged node identities.
  it("preserves unchanged nodes during unrelated animation/layout renders", () => {
    const view = render(<TopologyGraph agents={[agent]} />); const nodes = flow.props.nodes;
    view.rerender(<TopologyGraph agents={[agent]} animate />);
    expect(flow.props.nodes).toBe(nodes);
    expect(flow.props.nodes[0]).toBe(nodes[0]);
    expect(flow.props.edges.some(edge => edge.animated)).toBe(true);
  });
  it("preserves measurements when a fresh poll contains equivalent visible data", () => {
    const view = render(<TopologyGraph agents={[agent]} />); const nodes = flow.props.nodes;
    view.rerender(<TopologyGraph agents={[{ ...agent }]} devices={[]} alienAgents={[]} alienTasks={[]} />);
    expect(flow.props.nodes).toBe(nodes);
  });
  it("updates actual agent changes instead of retaining stale labels", () => {
    const view = render(<TopologyGraph agents={[agent]} />); const nodes = flow.props.nodes;
    view.rerender(<TopologyGraph agents={[{ ...agent, status: "suspended" }]} />);
    expect(flow.props.nodes).not.toBe(nodes);
    expect(flow.props.nodes.find(node => node.id === "agent-research")?.data.detail).toContain("suspended");
  });
  it("adds and removes members when the saved inventory changes", () => {
    const view = render(<TopologyGraph agents={[]} />); expect(flow.props.nodes).toHaveLength(3);
    view.rerender(<TopologyGraph agents={[agent]} />); expect(flow.props.nodes).toHaveLength(4);
    view.rerender(<TopologyGraph agents={[]} />); expect(flow.props.nodes).toHaveLength(3);
  });
});
