"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import {
  Activity, Bot, Boxes, CheckCircle2, Cloud, Database, ExternalLink, Fingerprint,
  Gauge, Globe2, HardDrive, KeyRound, Layers3, Network, Pause, Play, Radio,
  RefreshCw, Server, ShieldCheck, Workflow, type LucideIcon,
} from "lucide-react";
import {
  Background, Controls, Handle, MarkerType, Panel, Position, ReactFlow,
  type Edge, type Node, type NodeProps,
} from "@xyflow/react";
import { useControlPlane } from "@/hooks/use-control-plane";

type Layer = "entry" | "experience" | "governance" | "execution" | "data" | "external";
type NodeStatus = "healthy" | "active" | "attention" | "restricted" | "planned" | "offline";

type ArchitectureNodeData = {
  label: string;
  kicker: string;
  summary: string;
  layer: Layer;
  status: NodeStatus;
  statusLabel: string;
  metric: string;
  icon: string;
  details: string[];
  href?: string;
};

type ArchitectureNode = Node<ArchitectureNodeData, "architecture">;

const icons: Record<string, LucideIcon> = {
  activity: Activity, agent: Bot, apps: Boxes, cloud: Cloud, database: Database,
  device: HardDrive, edge: Globe2, identity: Fingerprint, key: KeyRound,
  network: Network, policy: ShieldCheck, queue: Workflow, redis: Gauge, server: Server,
};

const statusStyles: Record<NodeStatus, { dot: string; border: string; badge: string }> = {
  healthy: { dot: "bg-ok-fill", border: "border-ok-line", badge: "bg-ok-soft text-ok" },
  active: { dot: "bg-info", border: "border-info-line", badge: "bg-info-soft text-info" },
  attention: { dot: "bg-warn-fill", border: "border-warn-line", badge: "bg-warn-soft text-warn" },
  restricted: { dot: "bg-violet", border: "border-violet-line", badge: "bg-violet-soft text-violet" },
  planned: { dot: "bg-faint", border: "border-dashed border-line-strong", badge: "bg-surface-3 text-faint" },
  offline: { dot: "bg-bad-fill", border: "border-bad-line", badge: "bg-bad-soft text-bad" },
};

const layerMeta: Record<Layer, { label: string; color: string }> = {
  entry: { label: "Entry", color: "#82a68b" },
  experience: { label: "Experience", color: "#7b9eac" },
  governance: { label: "Authority", color: "#c28b63" },
  execution: { label: "Execution", color: "#9b83b4" },
  data: { label: "Data", color: "#6f9b82" },
  external: { label: "External", color: "var(--jv-accent)" },
};

function ArchitectureNodeCard({ data }: NodeProps<ArchitectureNode>) {
  const Icon = icons[data.icon] ?? Server;
  const style = statusStyles[data.status];
  return <div className={`w-[190px] rounded-xl border bg-surface/95 p-3.5 shadow-[0_12px_35px_rgba(0,0,0,.22)] backdrop-blur ${style.border}`}>
    <Handle id="in-left" type="target" position={Position.Left} className="!size-2 !border-2 !border-canvas !bg-faint" />
    <Handle id="in-top" type="target" position={Position.Top} className="!size-2 !border-2 !border-canvas !bg-faint" />
    <div className="flex items-start gap-3">
      <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-line bg-ink/[.055] text-accent-text"><Icon size={17} /></span>
      <div className="min-w-0 flex-1"><span className="block truncate text-[8px] font-bold uppercase tracking-[.16em] text-faint">{data.kicker}</span><b className="mt-1 block truncate text-[12px] font-semibold text-ink">{data.label}</b></div>
    </div>
    <p className="mt-3 line-clamp-2 min-h-8 text-[9px] leading-4 text-muted">{data.summary}</p>
    <div className="mt-3 flex items-center gap-2 border-t border-line pt-2.5"><span className={`relative size-1.5 rounded-full ${style.dot} ${data.status === "healthy" ? "live-status-dot" : ""}`} /><span className={`rounded px-1.5 py-0.5 text-[7px] font-bold uppercase tracking-[.12em] ${style.badge}`}>{data.statusLabel}</span><b className="ml-auto font-mono text-[9px] text-ink-2">{data.metric}</b></div>
    <Handle id="out-right" type="source" position={Position.Right} className="!size-2 !border-2 !border-canvas !bg-accent" />
    <Handle id="out-bottom" type="source" position={Position.Bottom} className="!size-2 !border-2 !border-canvas !bg-accent" />
  </div>;
}

const nodeTypes = { architecture: ArchitectureNodeCard };

function stableTime(value: string) {
  const match = value?.match(/T(\d{2}:\d{2}:\d{2})/);
  return match?.[1] ?? "pending";
}

export function LiveArchitectureMap() {
  const { snapshot, loading, error, refresh } = useControlPlane();
  const [layer, setLayer] = useState<Layer | "all">("all");
  const [traffic, setTraffic] = useState(true);
  const [selectedID, setSelectedID] = useState("api");

  const activeRuns = snapshot.records.runs.filter((run) => ["queued", "running", "waiting_provider", "cancel_requested"].includes(run.status)).length;
  const activeDevices = snapshot.devices.filter((device) => device.status === "active").length;
  const onlineProjects = snapshot.records.projects.filter((project) => project.deployment_status === "online").length;
  const backendLive = snapshot.backendStatus === "healthy";

  const baseNodes = useMemo<ArchitectureNode[]>(() => {
    const liveStatus: NodeStatus = backendLive ? "healthy" : "offline";
    const liveLabel = backendLive ? "connected" : "offline";
    const authorityStatus: NodeStatus = snapshot.approvals.length ? "attention" : "healthy";
    return [
      architectureNode("operators", 350, 0, "Human and service clients", "Trusted entry", "Browser sessions, CLI tokens and scoped automation identities.", "entry", liveStatus, liveLabel, "3 channels", "identity", ["WorkOS or organization-scoped token", "Role and membership resolved server-side", "Humans retain decision authority"], "/users"),
      architectureNode("devices", 0, 175, "Connected computers", "Remote execution", "Signed outbound agents on Windows, macOS and Linux.", "entry", activeDevices ? "healthy" : "active", activeDevices ? "connected" : "ready", `${activeDevices}/${snapshot.devices.length}`, "device", ["Ed25519 device identity", "Workspace confinement and capability grants", "Command execution requires exact approval"], "/devices"),
      architectureNode("edge", 350, 175, "HTTPS edge", "Public boundary", "Single TLS control domain; application routes only.", "experience", liveStatus, liveLabel, backendLive ? "TLS" : "—", "edge", ["Stable endpoint for browsers and devices", "Caddy on VPS or managed load balancer", "Databases remain private"]),
      architectureNode("next", 350, 350, "Next.js experience plane", "Product UI", "Mission Control, documentation and authenticated server adapters.", "experience", backendLive ? "healthy" : "offline", liveLabel, `${onlineProjects} apps`, "apps", ["HTTP-only authenticated session", "Typed server-side API adapters", "Browser credentials never enter client JavaScript"], "/dashboard"),
      architectureNode("apps", 700, 350, "Project applications", "Independent products", "World Future Radar and Fly-Brain receive separately routed product traffic.", "external", onlineProjects ? "healthy" : "attention", onlineProjects ? "online" : "check", `${onlineProjects} online`, "apps", ["Separate builds and health endpoints", "Linked through the project portfolio", "Shared authority remains in Rori"], "/portfolio"),
      architectureNode("identity", 0, 525, "Identity resolver", "Principal service", "Resolves session, personal, service and device identities into one principal.", "governance", liveStatus, backendLive ? "enforced" : "offline", "scoped", "identity", ["Validates issuer, audience and expiry", "Binds exactly one active organization", "Caller cannot select an arbitrary tenant"], "/users"),
      architectureNode("api", 350, 525, "Go control API", "Control plane", "Validates principal, request shape and domain command before persistence.", "governance", liveStatus, liveLabel, `${snapshot.totals.runs} runs`, "server", ["Strict request decoding", "Organization scope comes from the principal", "Every state change commits with its event"], "/activity"),
      architectureNode("redis", 700, 525, "Redis control state", "Distributed guard", "Atomic limits, provider leases and circuit-breaker state.", "data", backendLive ? "active" : "offline", liveLabel, "bounded", "redis", ["Principal and organization token buckets", "Provider concurrency leases", "Conservative read fallback"]),
      architectureNode("authority", 350, 700, "Authority and approvals", "Enforcement", "Capabilities, policy checks and immutable human approvals.", "governance", authorityStatus, snapshot.approvals.length ? "review" : "enforced", `${snapshot.approvals.length} pending`, "policy", ["Identity and organization boundary", "Models can propose but cannot approve", "Executable effects remain bounded"], "/approvals"),
      architectureNode("intake", 350, 875, "Atomic run intake", "Durable submission", "Freezes execution context and commits the Temporal outbox.", "execution", liveStatus, backendLive ? "ready" : "offline", `${activeRuns} active`, "queue", ["Stable workflow and operation IDs", "One active run per session", "Duplicate delivery remains idempotent"], "/missions"),
      architectureNode("postgres", 700, 875, "PostgreSQL", "Application truth", "Tenant-scoped runs, messages, events, approvals and outboxes.", "data", liveStatus, liveLabel, `${snapshot.records.events.length} events`, "database", ["Forced row-level security", "Transactions bind state and events", "Opaque IDs plus readable references"], "/audit"),
      architectureNode("temporal", 350, 1050, "Temporal workflows", "Durable history", "Retry timers, cancellation and workflow replay survive restarts.", "execution", backendLive ? "healthy" : "offline", liveLabel, activeRuns ? `${activeRuns} in flight` : "idle", "activity", ["Versioned organization-aware workflow", "Side effects stay in activities", "Saved successful steps are reused"], "/traces"),
      architectureNode("workers", 350, 1225, "Manager and specialists", "Agent runtime", "Executive, research, engineering and critic activities.", "execution", backendLive ? "active" : "offline", backendLive ? "available" : "offline", `${snapshot.agents.length} identities`, "agent", ["Eight executive rounds", "Twelve specialist jobs", "Automatic critic review"], "/agents"),
      architectureNode("evidence", 700, 1225, "Evidence and decisions", "Knowledge records", "Stable checkpoints, evidence, artifacts and explicit decision lifecycle.", "data", backendLive ? "healthy" : "offline", liveLabel, `${snapshot.records.evidence.length} items`, "key", ["Supplied and model knowledge are labeled", "Accepted decision content is immutable", "Every record can be traced to its run"], "/evidence"),
      architectureNode("providers", 350, 1400, "Model providers", "External boundary", "OpenAI executive path with routed specialist providers.", "external", backendLive ? "active" : "offline", backendLive ? "routed" : "offline", "leased", "cloud", ["Credential metadata never reaches the browser", "Retries follow durable provider backoff", "Model and reasoning level freeze per run"], "/settings/vault"),
      architectureNode("tools", 700, 1400, "Tool and retrieval gateway", "Future capability", "Policy-bound web, GitHub, MCP and sandbox execution.", "external", "planned", "planned", "v0.4+", "network", ["General tool execution is not connected", "Every future effect must produce a receipt", "Sandbox and MCP validation remain release work"], "/tools"),
    ];
  }, [activeDevices, activeRuns, backendLive, onlineProjects, snapshot]);

  const nodes = useMemo(() => baseNodes.map((node) => ({
    ...node,
    style: { opacity: layer === "all" || node.data.layer === layer ? 1 : 0.18, transition: "opacity 180ms ease" },
    selectable: true,
  })), [baseNodes, layer]);

  const edges = useMemo<Edge[]>(() => {
    const definitions: Array<{ id: string; source: string; target: string; label: string; layer: Layer; operational: boolean; sourceHandle: "out-right" | "out-bottom"; targetHandle: "in-left" | "in-top" }> = [
      { id: "operators-edge", source: "operators", target: "edge", label: "authenticated HTTPS", layer: "entry", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "devices-edge", source: "devices", target: "edge", label: "signed device request", layer: "entry", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "edge-next", source: "edge", target: "next", label: "route console traffic", layer: "experience", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "edge-apps", source: "edge", target: "apps", label: "route product traffic", layer: "experience", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "next-api", source: "next", target: "api", label: "server-side API call", layer: "experience", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "identity-api", source: "identity", target: "api", label: "principal + organization", layer: "governance", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "api-redis", source: "api", target: "redis", label: "check limit / acquire lease", layer: "governance", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "api-authority", source: "api", target: "authority", label: "evaluate capability", layer: "governance", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "authority-intake", source: "authority", target: "intake", label: "allow or exact approval", layer: "governance", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "intake-postgres", source: "intake", target: "postgres", label: "commit run + event + outbox", layer: "data", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "intake-temporal", source: "intake", target: "temporal", label: "start stable workflow ID", layer: "execution", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "temporal-workers", source: "temporal", target: "workers", label: "schedule versioned activity", layer: "execution", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "workers-evidence", source: "workers", target: "evidence", label: "save checkpoint + evidence", layer: "data", operational: true, sourceHandle: "out-right", targetHandle: "in-left" },
      { id: "workers-providers", source: "workers", target: "providers", label: "invoke model with lease", layer: "external", operational: true, sourceHandle: "out-bottom", targetHandle: "in-top" },
      { id: "workers-tools", source: "workers", target: "tools", label: "future policy-bound effect", layer: "external", operational: false, sourceHandle: "out-right", targetHandle: "in-left" },
    ];
    return definitions.map((definition) => ({
      id: definition.id, source: definition.source, target: definition.target, sourceHandle: definition.sourceHandle, targetHandle: definition.targetHandle,
      type: "smoothstep",
      label: definition.label,
      labelShowBg: true,
      labelBgPadding: [6, 3] as [number, number],
      labelBgBorderRadius: 5,
      labelBgStyle: { fill: "var(--jv-bg)", fillOpacity: 0.94, stroke: "var(--jv-surface-3)", strokeWidth: 0.7 },
      labelStyle: { fill: "var(--jv-ink-2)", fontSize: 8, fontWeight: 650, letterSpacing: ".02em" },
      animated: definition.operational && traffic && backendLive,
      markerEnd: { type: MarkerType.ArrowClosed, color: definition.operational ? layerMeta[definition.layer].color : "var(--jv-muted)", width: 15, height: 15 },
      style: {
        stroke: definition.operational ? layerMeta[definition.layer].color : "var(--jv-muted)",
        strokeWidth: definition.operational ? 2 : 1.5,
        strokeDasharray: definition.operational ? undefined : "7 6",
        opacity: layer === "all" || layer === definition.layer ? 0.92 : 0.08,
        transition: "opacity 180ms ease",
      },
    }));
  }, [backendLive, layer, traffic]);

  const selected = baseNodes.find((node) => node.id === selectedID) ?? baseNodes[0];
  const selectedStyle = statusStyles[selected.data.status];

  return <section aria-labelledby="live-architecture-heading" className="mb-6 overflow-hidden rounded-2xl border border-line bg-canvas shadow-[0_20px_60px_rgba(0,0,0,.22)]">
    <header className="border-b border-line bg-canvas px-5 py-5 sm:px-6">
      <div className="flex flex-col gap-4 xl:flex-row xl:items-center">
        <div className="flex items-start gap-3"><span className="relative mt-0.5 grid size-10 place-items-center rounded-xl border border-ok-line bg-ok-soft text-ok"><Network size={19} /><span className={`absolute -right-1 -top-1 size-2.5 rounded-full border-2 border-canvas ${backendLive ? "bg-ok-fill" : "bg-bad-fill"}`} /></span><div><div className="flex flex-wrap items-center gap-2"><h2 id="live-architecture-heading" className="text-base font-semibold text-ink">Live architecture map</h2><span className={`rounded-full px-2 py-1 font-mono text-[8px] font-bold uppercase tracking-[.14em] ${backendLive ? "bg-ok-soft text-ok" : "bg-bad-soft text-bad"}`}>{backendLive ? "Backend connected" : "Backend unavailable"}</span></div><p className="mt-1 text-[11px] leading-5 text-muted">Backend-derived state overlaid on the system design. Select a component to inspect its responsibility and trust boundary.</p></div></div>
        <div className="flex flex-wrap items-center gap-2 xl:ml-auto">
          <button type="button" onClick={() => setTraffic((value) => !value)} className="inline-flex h-8 items-center gap-2 rounded-md border border-line bg-ink/[.04] px-3 text-[10px] font-semibold text-ink-2 hover:bg-hover/[.08]">{traffic ? <Pause size={12} /> : <Play size={12} />}{traffic ? "Pause traffic" : "Animate traffic"}</button>
          <button type="button" disabled={loading} onClick={() => void refresh()} className="inline-flex h-8 items-center gap-2 rounded-md border border-accent-fill bg-accent px-3 text-[10px] font-semibold text-white hover:bg-accent disabled:opacity-60"><RefreshCw size={12} className={loading ? "animate-spin" : ""} />Refresh state</button>
        </div>
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-2" role="group" aria-label="Architecture layer filter">
        <button type="button" onClick={() => setLayer("all")} className={`rounded-md border px-2.5 py-1.5 text-[9px] font-bold uppercase tracking-[.12em] ${layer === "all" ? "border-accent bg-accent/15 text-[#e5c1a2]" : "border-line text-faint hover:text-ink-2"}`}><Layers3 size={11} className="mr-1.5 inline" />All layers</button>
        {(Object.entries(layerMeta) as Array<[Layer, (typeof layerMeta)[Layer]]>).map(([id, item]) => <button key={id} type="button" onClick={() => setLayer(id)} className={`rounded-md border px-2.5 py-1.5 text-[9px] font-bold uppercase tracking-[.12em] ${layer === id ? "border-line bg-ink/[.08] text-ink" : "border-line text-faint hover:text-ink-2"}`}><span className="mr-1.5 inline-block size-1.5 rounded-full" style={{ backgroundColor: item.color }} />{item.label}</button>)}
        <span className="ml-auto hidden font-mono text-[9px] text-[#687169] sm:inline">Snapshot {stableTime(snapshot.fetchedAt)} UTC · polling 5s</span>
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-line pt-3 text-[9px] text-faint"><span><b className="text-ink-2">Direction rule:</b> caller → receiver</span><span><b className="text-ink-2">Edge label:</b> operation crossing the boundary</span><span><b className="text-ink-2">Response:</b> returns over the same connection</span><span className="flex items-center gap-1.5"><span className="inline-block w-5 border-t border-dashed border-line-strong" />planned, not active</span></div>
    </header>

    <div className="grid xl:grid-cols-[minmax(0,1fr)_310px]">
      <div className="relative h-[850px] border-b border-line xl:border-b-0 xl:border-r">
        <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} onNodeClick={(_, node) => setSelectedID(node.id)} defaultViewport={{ x: 92, y: 22, zoom: 0.68 }} minZoom={0.38} maxZoom={1.8} nodesDraggable panOnScroll selectionOnDrag>
          <Background color="var(--jv-line)" gap={28} size={1} />
          <Controls showInteractive={false} position="bottom-left" />
          <Panel position="top-left"><div className="rounded-md border border-line bg-canvas/85 px-2.5 py-1.5 font-mono text-[8px] uppercase tracking-[.12em] text-faint backdrop-blur">Drag to pan · scroll to zoom · nodes are movable</div></Panel>
        </ReactFlow>
      </div>

      <aside aria-label="Selected architecture component" className="flex min-h-[420px] flex-col bg-canvas p-5">
        <div className="flex items-center justify-between"><span className="text-[9px] font-bold uppercase tracking-[.16em] text-faint">Component inspector</span><span className={`rounded px-2 py-1 text-[8px] font-bold uppercase tracking-[.12em] ${selectedStyle.badge}`}>{selected.data.statusLabel}</span></div>
        <div className="mt-5 flex items-start gap-3"><span className="grid size-11 place-items-center rounded-xl border border-line bg-ink/[.05] text-accent-text">{(() => { const Icon = icons[selected.data.icon] ?? Server; return <Icon size={20} />; })()}</span><div className="min-w-0"><span className="text-[9px] font-bold uppercase tracking-[.14em]" style={{ color: layerMeta[selected.data.layer].color }}>{selected.data.kicker}</span><h3 className="mt-1 text-lg font-semibold tracking-tight text-ink">{selected.data.label}</h3></div></div>
        <p className="mt-4 text-xs leading-5 text-muted">{selected.data.summary}</p>
        <div className="mt-5 rounded-lg border border-line bg-black/10 p-3"><span className="text-[8px] font-bold uppercase tracking-[.14em] text-[#687169]">Live measure</span><b className="mt-1 block font-mono text-xl text-ink">{selected.data.metric}</b></div>
        <div className="mt-5 space-y-3">{selected.data.details.map((detail) => <div key={detail} className="flex gap-2 text-[10px] leading-4 text-muted"><CheckCircle2 size={13} className="mt-0.5 shrink-0 text-faint" /><span>{detail}</span></div>)}</div>
        {selected.data.href && <Link href={selected.data.href} className="mt-6 inline-flex h-9 items-center justify-center gap-2 rounded-md border border-accent-line bg-accent-soft text-[10px] font-semibold text-accent-text hover:bg-accent-soft">Open operational view <ExternalLink size={12} /></Link>}
        <div className="mt-auto border-t border-line pt-5"><div className="flex items-center gap-2"><Radio size={12} className={backendLive ? "text-ok" : "text-bad"} /><span className="text-[9px] text-faint">{error ?? (backendLive ? "Snapshot connected to PostgreSQL-backed API records." : "Architecture remains viewable without operational telemetry.")}</span></div></div>
      </aside>
    </div>

    <footer className="border-t border-line bg-canvas px-5 py-3">
      <div className="flex items-center gap-5 overflow-x-auto whitespace-nowrap text-[9px] text-faint">
        <span><b className="text-[#d7d1c7]">{snapshot.totals.runs}</b> runs</span><span><b className="text-[#d7d1c7]">{snapshot.totals.jobs}</b> jobs</span><span><b className="text-[#d7d1c7]">{snapshot.records.events.length}</b> durable events</span><span><b className="text-[#d7d1c7]">{snapshot.totals.evidence}</b> evidence records</span><span><b className="text-[#d7d1c7]">{snapshot.totals.devices}</b> computers</span><span><b className="text-[#d7d1c7]">{snapshot.approvals.length}</b> approvals waiting</span>
        <span className="ml-auto flex items-center gap-2"><span className={`size-1.5 rounded-full ${backendLive ? "bg-ok-fill" : "bg-bad-fill"}`} />{backendLive ? "Live backend records" : snapshot.backendStatus === "connecting" ? "Connecting to the backend" : "Backend unavailable"}</span>
      </div>
    </footer>
  </section>;
}

function architectureNode(id: string, x: number, y: number, label: string, kicker: string, summary: string, layer: Layer, status: NodeStatus, statusLabel: string, metric: string, icon: string, details: string[], href?: string): ArchitectureNode {
  return { id, type: "architecture", position: { x, y }, data: { label, kicker, summary, layer, status, statusLabel, metric, icon, details, href } };
}
