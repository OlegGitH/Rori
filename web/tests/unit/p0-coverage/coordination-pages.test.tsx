// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { FabricPage, Meter, SocialGraphPage, SwarmPage, TopologyPage } from "@/features/platform/coordination";
import type { Finding } from "@/types/platform";

const platform = vi.hoisted(() => ({ graph: vi.fn(), swarm: vi.fn(), fabric: vi.fn(), topology: vi.fn() }));
vi.mock("@/services/platform", () => ({ platform }));

const now = "2026-10-25T12:00:00Z";
const graph = () => ({ days: 30, nodes: [{ id: "jarvis", label: "Rori", kind: "orchestrator" }, { id: "research", label: "Research", kind: "role" }, { id: "critic", label: "Critic", kind: "role" }, { id: "mac", label: "A very long build computer name", kind: "computer" }],
  edges: [{ from: "jarvis", to: "research", kind: "delegation", count: 12, failures: 1, cost_usd: 0.42 }, { from: "critic", to: "research", kind: "review", count: 5, failures: 0, cost_usd: 0 }, { from: "jarvis", to: "mac", kind: "device_action", count: 2, failures: 0, cost_usd: 0 }, { from: "ghost", to: "jarvis", kind: "decision", count: 1, failures: 0, cost_usd: 0 }] });
const finding = (patch: Partial<Finding> = {}): Finding => ({ id: "f1", ref: "FND-1", kind: "swarm" as Finding["kind"], rule: "retry-storm", severity: "high", title: "Retry storm", detail: "Five identical calls", subject_type: "run", subject_id: "run-9", run_id: null, evidence: null, status: "open", occurrences: 3, incident_id: null, first_seen: now, last_seen: now, ...patch });
const rows = (table: HTMLElement) => [...table.querySelectorAll("tbody tr")].map((row) => [...row.querySelectorAll("td")].map((cell) => cell.textContent));

beforeEach(() => {
  vi.resetAllMocks();
  platform.graph.mockResolvedValue(graph());
  platform.swarm.mockResolvedValue({ findings: [finding()], active_runs: 4, waiting_runs: 1, max_jobs: 12 });
  platform.fabric.mockResolvedValue({ worker: { pollers: 2, last_poll: now }, channels: [
    { key: "delegation", from: "Rori", to: "Specialists", transport: "Temporal", messages_24h: 40, failures_24h: 4, p50_ms: 812.4, backlog: 3, oldest_queued: now, last_activity: now },
    { key: "webhooks", from: "Outbox", to: "Webhooks", transport: "HTTPS", messages_24h: 0, failures_24h: 0, p50_ms: 0, backlog: 0, oldest_queued: null, last_activity: null }] });
  platform.topology.mockResolvedValue({ nodes: [{ id: "api", label: "API", kind: "service", status: "healthy", detail: "200 OK" }, { id: "temporal", label: "Temporal", kind: "orchestrator", status: "down", detail: "connection refused" }, { id: "gw", label: "A gateway with a very long name", kind: "provider", status: "degraded", detail: "slow" }],
    edges: [{ from: "api", to: "temporal", label: "workflows", status: "down" }, { from: "api", to: "missing", label: "ignored", status: "healthy" }] });
});
afterEach(() => { cleanup(); });

describe("social graph", () => {
  it("lists interactions by volume and ignores edges to unknown nodes in the drawing", async () => {
    render(<SocialGraphPage />);
    await screen.findByText("All interactions", {}, { timeout: 5000 });
    const table = screen.getByRole("table");
    expect(rows(table)[0]).toEqual(["Rori", "Research", "Delegation", "12", "1", "$0.42"]);
    expect(rows(table).map((r) => r[5])).toContain("—");
    // The unknown "ghost" node keeps its raw ID in the table but has no line in the drawing.
    expect(rows(table).some((r) => r[0] === "ghost")).toBe(true);
    expect(screen.getByRole("img", { name: "Interaction graph" }).querySelectorAll("line")).toHaveLength(3);
    expect(screen.getByText("A very long build com…")).toBeDefined();
  });

  it("focuses one participant by click or keyboard and toggles back", async () => {
    render(<SocialGraphPage />);
    await screen.findByText("All interactions", {}, { timeout: 5000 });
    fireEvent.click(screen.getByRole("button", { name: "Critic" }));
    expect(screen.getByText("Interactions of Critic")).toBeDefined();
    expect(rows(screen.getByRole("table"))).toHaveLength(1);
    fireEvent.keyDown(screen.getByRole("button", { name: "Critic" }), { key: "Enter" });
    expect(screen.getByText("All interactions")).toBeDefined();
    fireEvent.keyDown(screen.getByRole("button", { name: "Research" }), { key: " " });
    expect(rows(screen.getByRole("table"))).toHaveLength(2);
  });

  it("reloads for another window and shows an empty state", async () => {
    render(<SocialGraphPage />);
    await screen.findByText("All interactions", {}, { timeout: 5000 });
    platform.graph.mockResolvedValue({ days: 7, nodes: [], edges: [] });
    fireEvent.change(screen.getByRole("combobox", { name: "Window" }), { target: { value: "7" } });
    await waitFor(() => expect(platform.graph).toHaveBeenLastCalledWith(7));
    expect(await screen.findByText("No interactions in this window")).toBeDefined();
  });
});

describe("swarm detector and fabric", () => {
  it("shows live run counts and swarm findings, or that none crossed a rule", async () => {
    render(<SwarmPage />);
    await screen.findByText("Retry storm", {}, { timeout: 5000 });
    expect(screen.getByText("Five identical calls")).toBeDefined();
    expect(screen.getByText("run: run-9")).toBeDefined();
    expect(screen.getByText(/^3× · /)).toBeDefined();
    cleanup();
    platform.swarm.mockResolvedValue({ findings: [], active_runs: 0, waiting_runs: 0, max_jobs: 12 });
    render(<SwarmPage />);
    expect(await screen.findByText("No collective anomalies", {}, { timeout: 5000 })).toBeDefined();
  });

  it("totals channel traffic and highlights failures, latency and backlog", async () => {
    render(<FabricPage />);
    await screen.findByText("Rori → Specialists", {}, { timeout: 5000 });
    const table = screen.getByRole("table");
    expect(rows(table)[0].slice(2, 5)).toEqual(["40", "4 (10%)", "812 ms"]);
    expect(rows(table)[0][5]).toMatch(/^3oldest /);
    expect(rows(table)[1].slice(3, 6)).toEqual(["0", "—", "0"]);
    expect(screen.getByText("Messages (24 h)").closest(".rounded-lg")?.textContent).toContain("40");
    expect(screen.getByText(/Last poll/)).toBeDefined();
  });

  it("flags a worker fleet that has stopped polling", async () => {
    platform.fabric.mockResolvedValue({ worker: { pollers: 0, last_poll: null }, channels: [] });
    render(<FabricPage />);
    expect(await screen.findByText("No worker polling", {}, { timeout: 5000 })).toBeDefined();
  });
});

describe("topology and meters", () => {
  it("counts components that are down and shows their live detail", async () => {
    render(<TopologyPage />);
    expect(await screen.findByText("1 down", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText("connection refused")).toBeDefined();
    const map = screen.getByRole("img", { name: "System topology" });
    // The edge to an unknown component is skipped; the dashed edge marks an unhealthy link.
    expect(map.querySelectorAll("path")).toHaveLength(1);
    expect(map.querySelector("path")?.getAttribute("stroke-dasharray")).toBe("4 4");
    expect(within(map).getByText("A gateway with a …")).toBeDefined();
    cleanup();
    platform.topology.mockResolvedValue({ nodes: [{ id: "api", label: "API", kind: "service", status: "healthy", detail: "ok" }], edges: [] });
    render(<TopologyPage />);
    expect(await screen.findByText("all reachable", {}, { timeout: 5000 })).toBeDefined();
  });

  it.each([[2, 10, "bg-ok-fill"], [6, 10, "bg-warn-fill"], [9, 10, "bg-bad-fill"]])("colours a %i/%i meter by load", (value, max, tone) => {
    render(<Meter value={value} max={max} label="Jobs" />);
    expect(screen.getByText(`${value} / ${max}`)).toBeDefined();
    expect(screen.getByRole("progressbar", { name: "Jobs" }).firstElementChild?.className).toContain(tone);
  });

  it("surfaces load failures", async () => {
    platform.topology.mockRejectedValue(new Error("Topology probe failed"));
    render(<TopologyPage />);
    expect(await screen.findByText("Topology probe failed", {}, { timeout: 5000 })).toBeDefined();
  });
});
