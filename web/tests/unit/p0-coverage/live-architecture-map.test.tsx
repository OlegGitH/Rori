// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ComponentType, ReactNode } from "react";
import { LiveArchitectureMap } from "@/features/documentation/live-architecture-map";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { ControlPlaneSnapshot } from "@/types/control-plane";

type FlowNode = { id: string; type: string; data: Record<string, unknown>; style: { opacity: number } };
type FlowEdge = { id: string; animated: boolean; style: { opacity: number; strokeDasharray?: string } };
const flow = vi.hoisted(() => ({ edges: [] as FlowEdge[] }));
vi.mock("@xyflow/react", () => ({
  // Renders each node through the page's own node type so card branches run; edges are captured for assertions.
  ReactFlow: ({ nodes, edges, nodeTypes, onNodeClick, children }: { nodes: FlowNode[]; edges: FlowEdge[]; nodeTypes: Record<string, ComponentType<{ data: unknown }>>; onNodeClick: (event: unknown, node: FlowNode) => void; children: ReactNode }) => {
    flow.edges = edges;
    return <div>{nodes.map((node) => { const Card = nodeTypes[node.type]; return <div key={node.id} data-testid={`node-${node.id}`} data-opacity={node.style.opacity} onClick={(event) => onNodeClick(event, node)}><Card data={node.data} /></div>; })}{children}</div>;
  },
  Background: () => null, Controls: () => null, Handle: () => null, Panel: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  MarkerType: { ArrowClosed: "arrowclosed" }, Position: { Left: "left", Right: "right", Top: "top", Bottom: "bottom" },
}));
const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, loading: false, error: null as string | null, refresh: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));

function live(): ControlPlaneSnapshot {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  snapshot.fetchedAt = "2026-10-25T12:34:56Z";
  snapshot.records.runs = [{ status: "running" }, { status: "waiting_provider" }, { status: "completed" }] as ControlPlaneSnapshot["records"]["runs"];
  snapshot.records.projects = [{ deployment_status: "online" }, { deployment_status: "offline" }] as ControlPlaneSnapshot["records"]["projects"];
  snapshot.records.events = [{ id: 1 }, { id: 2 }, { id: 3 }] as ControlPlaneSnapshot["records"]["events"];
  snapshot.records.evidence = [{ id: "e" }] as ControlPlaneSnapshot["records"]["evidence"];
  snapshot.devices = [{ status: "active" }, { status: "suspended" }] as ControlPlaneSnapshot["devices"];
  snapshot.approvals = [{ id: "a" }] as ControlPlaneSnapshot["approvals"];
  snapshot.agents = [{ id: "x" }, { id: "y" }] as ControlPlaneSnapshot["agents"];
  snapshot.totals = { ...snapshot.totals, runs: 3, jobs: 7, evidence: 1, devices: 2 };
  return snapshot;
}
const node = (id: string) => screen.getByTestId(`node-${id}`);
const inspector = () => screen.getByRole("complementary", { name: "Selected architecture component" });

beforeEach(() => { control.snapshot = live(); control.loading = false; control.error = null; control.refresh = vi.fn(); });
afterEach(() => { cleanup(); });

describe("live architecture map", () => {
  it("overlays live counts on the design and animates operational edges", () => {
    render(<LiveArchitectureMap />);
    expect(screen.getByText("Backend connected")).toBeDefined();
    expect(screen.getByText("Snapshot 12:34:56 UTC · polling 5s")).toBeDefined();
    expect(within(node("devices")).getByText("1/2")).toBeDefined();
    expect(within(node("apps")).getByText("1 online")).toBeDefined();
    expect(within(node("intake")).getByText("2 active")).toBeDefined();
    expect(within(node("temporal")).getByText("2 in flight")).toBeDefined();
    expect(within(node("authority")).getByText("review")).toBeDefined();
    expect(within(node("postgres")).getByText("3 events")).toBeDefined();
    expect(within(node("tools")).getByText("planned")).toBeDefined();
    // The planned tool edge is dashed and never animated.
    const tools = flow.edges.find((edge) => edge.id === "workers-tools")!;
    expect([tools.animated, tools.style.strokeDasharray]).toEqual([false, "7 6"]);
    expect(flow.edges.filter((edge) => edge.animated)).toHaveLength(14);
    expect(within(inspector()).getByRole("heading", { name: "Go control API" })).toBeDefined();
    expect(within(inspector()).getByText("3 runs")).toBeDefined();
    expect(screen.getByText("Snapshot connected to PostgreSQL-backed API records.")).toBeDefined();
    expect(screen.getByText("Live backend records")).toBeDefined();
  });

  it("inspects a selected component and links to its operational view", () => {
    render(<LiveArchitectureMap />);
    fireEvent.click(node("evidence"));
    expect(within(inspector()).getByRole("heading", { name: "Evidence and decisions" })).toBeDefined();
    expect(within(inspector()).getByText("Supplied and model knowledge are labeled")).toBeDefined();
    expect(within(inspector()).getByRole("link", { name: /Open operational view/ }).getAttribute("href")).toBe("/evidence");
    fireEvent.click(node("redis"));
    expect(within(inspector()).queryByRole("link")).toBeNull();
  });

  it("fades other layers, pauses traffic and refreshes on demand", () => {
    render(<LiveArchitectureMap />);
    fireEvent.click(screen.getByRole("button", { name: "Data" }));
    expect(node("postgres").dataset.opacity).toBe("1");
    expect(node("api").dataset.opacity).toBe("0.18");
    expect(flow.edges.find((edge) => edge.id === "intake-postgres")!.style.opacity).toBe(0.92);
    expect(flow.edges.find((edge) => edge.id === "next-api")!.style.opacity).toBe(0.08);
    fireEvent.click(screen.getByRole("button", { name: /All layers/ }));
    expect(node("api").dataset.opacity).toBe("1");
    fireEvent.click(screen.getByRole("button", { name: "Pause traffic" }));
    expect(flow.edges.some((edge) => edge.animated)).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Animate traffic" }));
    expect(flow.edges.some((edge) => edge.animated)).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Refresh state" }));
    expect(control.refresh).toHaveBeenCalledOnce();
  });

  it("stays viewable without telemetry and shows the backend error", () => {
    control.snapshot = emptyControlPlaneSnapshot();
    control.snapshot.source = "demo";
    control.loading = true;
    control.error = "Snapshot request failed (502)";
    render(<LiveArchitectureMap />);
    expect(screen.getByText("Backend unavailable")).toBeDefined();
    expect(screen.getByText("Snapshot pending UTC · polling 5s")).toBeDefined();
    expect((screen.getByRole("button", { name: "Refresh state" }) as HTMLButtonElement).disabled).toBe(true);
    expect(within(node("devices")).getByText("ready")).toBeDefined();
    expect(within(node("apps")).getByText("check")).toBeDefined();
    expect(within(node("temporal")).getByText("idle")).toBeDefined();
    expect(within(node("edge")).getByText("—")).toBeDefined();
    expect(within(node("authority")).getByText("enforced")).toBeDefined();
    expect(within(node("api")).getAllByText("offline").length).toBeGreaterThan(0);
    expect(flow.edges.some((edge) => edge.animated)).toBe(false);
    expect(screen.getByText("Snapshot request failed (502)")).toBeDefined();
    expect(screen.getByText("Demonstration fallback")).toBeDefined();
  });

  it("explains the missing telemetry when there is no error", () => {
    control.snapshot.backendStatus = "unavailable";
    render(<LiveArchitectureMap />);
    expect(screen.getByText("Architecture remains viewable without operational telemetry.")).toBeDefined();
  });
});
