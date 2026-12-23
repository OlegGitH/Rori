"use client";
import { Background, Controls, Handle, Position, ReactFlow, type Edge, type Node, type NodeProps, type ReactFlowInstance } from "@xyflow/react";
import { useEffect, useMemo, useRef } from "react";
import Link from "next/link";
import { alienTopologyMembers } from "@/features/alien-agents/alien-topology";
import { AlienAgentDot } from "@/features/alien-agents/alien-agent-dot";
import type { AlienAgent, AlienTask } from "@/types/alien-agents";
import { Bot, Cloud, Database, Globe2, Server, Shield } from "lucide-react";
import type { Agent, BackendDevice } from "@/types/control-plane";

type Data = { label: string; detail: string; kind: string; risk?: string; role?: string; href?: string; leaseActive?: boolean; interrupted?: boolean };
function ControlNode({ data }: NodeProps<Node<Data>>) {
  if (data.kind === "alien") return <div className="w-40 text-center"><Handle type="target" position={Position.Top} className="!size-1.5 !bg-accent" /><Link href={data.href ?? "/alien-agents"} className="nodrag flex flex-col items-center rounded-lg p-2 focus-visible:outline-2 focus-visible:outline-accent"><AlienAgentDot active={data.leaseActive} interrupted={data.interrupted} className="size-9 bg-surface" label={`Alien Agent · ${data.label} · ${data.detail}`} /><b className="mt-1 max-w-full truncate text-[10px] text-ink">{data.label}</b><span className="text-[8px] text-muted">{data.detail}</span></Link></div>;
  const icons = { agent: Bot, resource: Database, service: Server, internet: Globe2, security: Shield, cloud: Cloud };
  const Icon = icons[data.kind as keyof typeof icons] ?? Bot;
  const ring = data.risk === "critical" ? "border-bad-line bg-bad-soft" : data.risk === "warning" ? "border-warn-line bg-warn-soft" : data.kind === "agent" ? "border-accent-line bg-surface" : "border-line-strong bg-surface-2";
  return <div className={`min-w-32 rounded-lg border-2 px-3 py-2 shadow-sm ${ring}`}><Handle type="target" position={Position.Top} className="!size-1.5 !bg-faint" /><div className="flex items-center gap-2"><span className="rounded bg-surface p-1 shadow-sm"><Icon size={14} className="text-accent-text" /></span><div><b className="block text-[11px] text-ink">{data.label}</b><small className="block text-[8px] uppercase tracking-wide text-faint">{data.detail}</small></div></div><Handle type="source" position={Position.Bottom} className="!size-1.5 !bg-faint" /></div>;
}
const nodes: Node<Data>[] = [
  { id: "jarvis", position: { x: 310, y: 10 }, data: { label: "Rori", detail: "orchestrator", kind: "agent" }, type: "control" },
  { id: "research", position: { x: 80, y: 130 }, data: { label: "Research", detail: "active · risk 24", kind: "agent" }, type: "control" },
  { id: "coding", position: { x: 310, y: 130 }, data: { label: "Coding", detail: "active · risk 42", kind: "agent", risk: "warning" }, type: "control" },
  { id: "security", position: { x: 540, y: 130 }, data: { label: "Security", detail: "active · risk 9", kind: "security" }, type: "control" },
  { id: "mcp", position: { x: 10, y: 270 }, data: { label: "MCP Gateway", detail: "8 servers", kind: "service" }, type: "control" },
  { id: "db", position: { x: 210, y: 270 }, data: { label: "PostgreSQL", detail: "internal data", kind: "resource" }, type: "control" },
  { id: "sandbox", position: { x: 410, y: 270 }, data: { label: "Sandbox", detail: "isolated compute", kind: "cloud" }, type: "control" },
  { id: "internet", position: { x: 610, y: 270 }, data: { label: "External Internet", detail: "allowlisted", kind: "internet", risk: "warning" }, type: "control" },
];
const edge = (id: string, source: string, target: string, color = "var(--jv-ok)", blocked = false): Edge => ({ id, source, target, animated: !blocked, style: { stroke: blocked ? "var(--jv-bad)" : color, strokeWidth: 1.8, strokeDasharray: blocked ? "6 5" : undefined } });
const edges = [edge("e1", "jarvis", "research"), edge("e2", "jarvis", "coding", "var(--jv-warn)"), edge("e3", "jarvis", "security"), edge("e4", "research", "mcp"), edge("e5", "research", "db"), edge("e6", "coding", "sandbox", "var(--jv-warn)"), edge("e7", "security", "internet"), edge("e8", "coding", "internet", "var(--jv-bad)", true)];

function liveTopology(agents: Agent[], devices: BackendDevice[], aliens: AlienAgent[], tasks: AlienTask[], projectID?: string) {
  const root: Node<Data> = { id: "jarvis", position: { x: 310, y: 10 }, data: { label: "Rori", detail: "durable orchestrator", kind: "agent" }, type: "control" };
  const children: Node<Data>[] = agents.filter((agent) => agent.id !== "agent-jarvis").slice(0, 5).map((agent, index) => ({
    id: `agent-${agent.id}`,
    position: { x: 10 + index * 155, y: 130 },
    data: { label: agent.name, detail: `${agent.status} · ${agent.type}`, kind: "agent", role: agent.name.toLowerCase().includes("research") ? "research" : agent.name.toLowerCase().includes("engineering") ? "engineering" : agent.name.toLowerCase().includes("critic") ? "critic" : undefined, risk: agent.status === "quarantined" ? "critical" : agent.status === "suspended" ? "warning" : undefined },
    type: "control",
  }));
  const infrastructure: Node<Data>[] = [
    { id: "postgres", position: { x: 90, y: 270 }, data: { label: "PostgreSQL", detail: "application records", kind: "resource" }, type: "control" },
    { id: "temporal", position: { x: 285, y: 270 }, data: { label: "Temporal", detail: "durable execution", kind: "service" }, type: "control" },
    ...devices.slice(0, 2).map((device, index) => ({ id: `device-${device.id}`, position: { x: 480 + index * 190, y: 270 }, data: { label: device.name, detail: `${device.platform} · ${device.status}`, kind: "cloud", risk: device.status === "revoked" ? "critical" : device.status === "suspended" ? "warning" : undefined }, type: "control" as const })),
  ];
  const liveEdges: Edge[] = [
    ...children.map((node, index) => edge(`agent-${index}`, "jarvis", node.id, node.data.risk === "warning" ? "var(--jv-warn)" : "var(--jv-ok)", node.data.risk === "critical")),
    edge("postgres-edge", "jarvis", "postgres", "var(--jv-accent)"),
    edge("temporal-edge", "jarvis", "temporal", "var(--jv-accent)"),
    ...devices.slice(0, 2).map((device, index) => edge(`device-edge-${index}`, "jarvis", `device-${device.id}`, device.status === "active" ? "var(--jv-ok)" : "var(--jv-faint)", device.status === "revoked")),
  ];
  const members = alienTopologyMembers(aliens, tasks, projectID);
  const alienNodes: Node<Data>[] = members.map((member, index) => ({ id: `alien-${member.agent.id}`, position: { x: (index % 5) * 170, y: 410 + Math.floor(index / 5) * 125 }, type: "control", data: { label: member.agent.name, detail: member.label, kind: "alien", href: member.href, leaseActive: member.leaseActive, interrupted: member.interrupted } }));
  for (const member of members) {
    const targets = member.roles.map((role) => role === "jarvis" ? root : children.find((node) => node.data.role === role)).filter((node): node is Node<Data> => !!node);
    for (const target of targets.length ? targets : [root]) liveEdges.push({ id: `collaboration-${member.agent.id}-${target.id}`, source: target.id, target: `alien-${member.agent.id}`, label: targets.length ? "assigned scope" : "project grant", animated: false, style: { stroke: "var(--jv-accent)", strokeDasharray: "4 5", strokeWidth: 1.5 }, labelStyle: { fontSize: 8, fill: "var(--jv-faint)" } });
  }
  return { nodes: [root, ...children, ...infrastructure, ...alienNodes], edges: liveEdges };
}

const nodeTypes = { control: ControlNode };
const fitOptions = { padding: 0.2, minZoom: 0.2, maxZoom: 1.4 };

export function TopologyGraph({ compact = false, agents, devices = [], animate = false, alienAgents = [], alienTasks = [], projectID }: { compact?: boolean; agents?: Agent[]; devices?: BackendDevice[]; animate?: boolean; alienAgents?: AlienAgent[]; alienTasks?: AlienTask[]; projectID?: string }) {
  const container = useRef<HTMLDivElement>(null);
  const instance = useRef<ReactFlowInstance<Node<Data>> | null>(null);
  // React Flow drops measured dimensions when controlled node objects change.
  // Keep equivalent saved graph data stable across parent layout/poll renders,
  // including fresh arrays with unchanged values. This graph contains JSON data
  // only; actual label/status/membership changes still produce a new graph.
  const description = JSON.stringify(agents ? liveTopology(agents, devices, alienAgents, alienTasks, projectID) : { nodes, edges });
  const graph = useMemo(() => JSON.parse(description) as { nodes: Node<Data>[]; edges: Edge[] }, [description]);
  const layout = graph.nodes.map((node) => node.id).join("|");
  useEffect(() => {
    let frame = 0;
    const fit = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(() => { void instance.current?.fitView(fitOptions); }); };
    const observer = new ResizeObserver(fit);
    if (container.current) observer.observe(container.current);
    fit();
    return () => { observer.disconnect(); cancelAnimationFrame(frame); };
  }, [layout]);
  return <div ref={container} className={compact ? "h-[350px]" : "h-[520px]"}><ReactFlow<Node<Data>, Edge> nodes={graph.nodes} edges={graph.edges.map((edge) => ({ ...edge, animated: animate && edge.animated }))} nodeTypes={nodeTypes} onInit={(flow) => { instance.current = flow; }} fitView fitViewOptions={fitOptions} minZoom={0.2} maxZoom={1.4} nodesDraggable={false}><Background color="var(--jv-line)" gap={24} size={1} /><Controls showInteractive={false} /></ReactFlow></div>;
}
