"use client";

import { useCallback, useMemo, useState } from "react";
import { Activity, Clock3, Network, Orbit, RadioTower, Users } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { Progress } from "@/components/ui/progress";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import type { GraphEdge, GraphNode, Topology } from "@/types/platform";
import { Empty, Loading, Notice, SeverityBadge, StatusBadge, Table, field, label, td, th, useResource, usd, when } from "./shared";

const edgeColor: Record<string, string> = { delegation: "var(--jv-accent)", review: "var(--jv-violet)", continuation: "var(--jv-warn)", device_action: "var(--jv-info)", decision: "var(--jv-ok)" };
const edgeLabel: Record<string, string> = { delegation: "Delegation", review: "Critic review", continuation: "Continuation", device_action: "Device action", decision: "Decision" };

function GraphCanvas({ nodes, edges, selected, onSelect }: { nodes: GraphNode[]; edges: GraphEdge[]; selected: string; onSelect: (id: string) => void }) {
  const size = 520, center = size / 2, radius = 190;
  const position = useMemo(() => {
    const map = new Map<string, { x: number; y: number }>();
    const others = nodes.filter((n) => n.id !== "jarvis");
    map.set("jarvis", { x: center, y: center });
    others.forEach((node, index) => { const angle = (index / Math.max(others.length, 1)) * Math.PI * 2 - Math.PI / 2; map.set(node.id, { x: center + Math.cos(angle) * radius, y: center + Math.sin(angle) * radius }); });
    return map;
  }, [nodes, center]);
  const max = Math.max(1, ...edges.map((e) => e.count));
  return <svg viewBox={`0 0 ${size} ${size}`} role="img" aria-label="Interaction graph" className="mx-auto h-auto w-full max-w-[520px]">
    <defs>{Object.entries(edgeColor).map(([kind, color]) => <marker key={kind} id={`arrow-${kind}`} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill={color} /></marker>)}</defs>
    {edges.map((edge) => { const a = position.get(edge.from), b = position.get(edge.to); if (!a || !b) return null; const dim = selected && edge.from !== selected && edge.to !== selected;
      const dx = b.x - a.x, dy = b.y - a.y, length = Math.hypot(dx, dy) || 1, end = { x: b.x - (dx / length) * 26, y: b.y - (dy / length) * 26 };
      return <line key={`${edge.kind}-${edge.from}-${edge.to}`} x1={a.x} y1={a.y} x2={end.x} y2={end.y} stroke={edgeColor[edge.kind] ?? "var(--jv-muted)"} strokeWidth={1.5 + (edge.count / max) * 4} strokeOpacity={dim ? 0.15 : 0.85} markerEnd={`url(#arrow-${edge.kind})`}><title>{`${edgeLabel[edge.kind] ?? edge.kind}: ${edge.count} (${edge.failures} failed)`}</title></line>; })}
    {nodes.map((node) => { const p = position.get(node.id)!; const active = node.id === selected; return <g key={node.id} role="button" tabIndex={0} aria-label={node.label} onClick={() => onSelect(active ? "" : node.id)} onKeyDown={(event) => { if (event.key === "Enter" || event.key === " ") onSelect(active ? "" : node.id); }} className="cursor-pointer outline-none">
      <circle cx={p.x} cy={p.y} r={node.id === "jarvis" ? 26 : 20} fill={active ? "var(--jv-accent-soft)" : "var(--jv-surface)"} stroke={active ? "var(--jv-accent)" : "var(--jv-line-strong)"} strokeWidth={2} />
      <text x={p.x} y={p.y + (node.id === "jarvis" ? 42 : 36)} textAnchor="middle" className="fill-ink-2 text-[11px]">{node.label.length > 22 ? `${node.label.slice(0, 21)}…` : node.label}</text>
      <text x={p.x} y={p.y + 4} textAnchor="middle" className="fill-muted text-[10px] font-semibold uppercase">{node.kind.slice(0, 3)}</text></g>; })}
  </svg>;
}

/** Who works with whom, from saved jobs, reviews, device jobs, and decisions. */
export function SocialGraphPage() {
  const [days, setDays] = useState(30);
  const load = useCallback(() => platform.graph(days), [days]);
  const { data, error } = useResource(load, 60_000);
  const [selected, setSelected] = useState("");
  const edges = (data?.edges ?? []).filter((e) => !selected || e.from === selected || e.to === selected);
  const nodeLabel = (id: string) => data?.nodes.find((n) => n.id === id)?.label ?? id;
  return <>
    <PageHeader eyebrow="Coordination" title="Social Graph" description="Interactions between Rori, specialist roles, computers, and people, counted from saved records. Thicker lines mean more interactions." actions={<label className={cn(label, "w-36")}>Window<select className={field} value={days} onChange={(event) => setDays(Number(event.target.value))}><option value={7}>7 days</option><option value={30}>30 days</option><option value={90}>90 days</option></select></label>} />
    <Notice error={error} />
    {!data ? <Loading /> : data.edges.length === 0 ? <Empty title="No interactions in this window">Runs that delegate, review, use computers, or propose decisions build this graph.</Empty> :
      <div className="grid gap-4 xl:grid-cols-[1fr_1fr]">
        <Card><CardContent><GraphCanvas nodes={data.nodes} edges={data.edges} selected={selected} onSelect={setSelected} />
          <div className="mt-3 flex flex-wrap gap-3 text-[11px] text-ink-2">{Object.entries(edgeLabel).map(([kind, text]) => <span key={kind} className="flex items-center gap-1.5"><span className="h-0.5 w-4 rounded" style={{ background: edgeColor[kind] }} />{text}</span>)}</div></CardContent></Card>
        <Card><CardHeader><CardTitle>{selected ? `Interactions of ${nodeLabel(selected)}` : "All interactions"}</CardTitle></CardHeader>
          <Table><thead><tr><th className={th}>From</th><th className={th}>To</th><th className={th}>Kind</th><th className={th}>Count</th><th className={th}>Failed</th><th className={th}>Cost</th></tr></thead>
            <tbody>{edges.sort((a, b) => b.count - a.count).map((e) => <tr key={`${e.kind}-${e.from}-${e.to}`} className="border-t border-line"><td className={td}>{nodeLabel(e.from)}</td><td className={td}>{nodeLabel(e.to)}</td><td className={td}>{edgeLabel[e.kind] ?? e.kind}</td><td className={cn(td, "tabular-nums")}>{e.count}</td><td className={cn(td, "tabular-nums", e.failures && "text-bad")}>{e.failures}</td><td className={cn(td, "tabular-nums")}>{e.cost_usd ? usd(e.cost_usd) : "—"}</td></tr>)}</tbody></Table></Card>
      </div>}
  </>;
}

/** Collective behavior: concurrent runs and the swarm rules' findings. */
export function SwarmPage() {
  const { data, error } = useResource(platform.swarm, 15_000);
  return <>
    <PageHeader eyebrow="Coordination" title="Swarm Detector" description="Watches many agents acting together: runaway delegation, repeated identical tool calls, retry storms, and chains of rejected work. Findings come from the sentinel's scans." />
    <Notice error={error} />
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-3">
        <MetricCard icon={Activity} label="Active runs" value={data.active_runs} caption="Running now" />
        <MetricCard icon={Clock3} label="Waiting runs" value={data.waiting_runs} caption="Parked on a provider or approval" />
        <MetricCard icon={Users} label="Delegation cap" value={data.max_jobs} caption="Jobs one run may start" />
      </div>
      <Card><CardHeader><CardTitle>Swarm findings</CardTitle></CardHeader>{data.findings.length === 0 ? <CardContent><Empty title="No collective anomalies">Nothing has crossed a swarm rule. The sentinel re-checks every five minutes.</Empty></CardContent> :
        <Table><thead><tr><th className={th}>Finding</th><th className={th}>Severity</th><th className={th}>Subject</th><th className={th}>Seen</th><th className={th}>Status</th></tr></thead><tbody>{data.findings.map((f) => <tr key={f.id} className="border-t border-line"><td className={td}><b className="block text-ink">{f.title}</b><span className="text-muted">{f.detail}</span></td><td className={td}><SeverityBadge severity={f.severity} /></td><td className={td}>{f.subject_type}: {f.subject_id}</td><td className={td}>{f.occurrences}× · {when(f.last_seen)}</td><td className={td}><StatusBadge status={f.status} /></td></tr>)}</tbody></Table>}</Card>
    </>}
  </>;
}

/** The inter-component communication fabric: every channel agents and
 *  services use to talk, with volume, failures, latency, and backlog. */
export function FabricPage() {
  const { data, error } = useResource(platform.fabric, 15_000);
  return <>
    <PageHeader eyebrow="Coordination" title="ICN Fabric" description="Every channel the system communicates over — delegation, reviews, provider calls, computer jobs, heartbeats, outbox dispatch, and webhooks — measured over the last 24 hours." />
    <Notice error={error} />
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-3">
        <MetricCard icon={RadioTower} label="Messages (24 h)" value={data.channels.reduce((sum, c) => sum + c.messages_24h, 0)} caption="Across all channels" />
        <MetricCard icon={Network} label="Failures (24 h)" value={data.channels.reduce((sum, c) => sum + c.failures_24h, 0)} severity={data.channels.some((c) => c.failures_24h) ? "warning" : "safe"} caption="Failed deliveries or calls" />
        <MetricCard icon={Orbit} label="Worker pollers" value={data.worker.pollers} severity={data.worker.pollers ? "safe" : "critical"} caption={data.worker.last_poll ? `Last poll ${when(data.worker.last_poll)}` : "No worker polling"} />
      </div>
      <Card><Table><thead><tr><th className={th}>Channel</th><th className={th}>Transport</th><th className={th}>Messages</th><th className={th}>Failures</th><th className={th}>p50</th><th className={th}>Backlog</th><th className={th}>Last activity</th></tr></thead>
        <tbody>{data.channels.map((c) => <tr key={c.key} className="border-t border-line"><td className={td}><b className="block text-ink">{c.from} → {c.to}</b><span className="text-muted">{c.key}</span></td><td className={td}>{c.transport}</td><td className={cn(td, "tabular-nums")}>{c.messages_24h}</td><td className={cn(td, "tabular-nums")}>{c.failures_24h ? <span className="text-bad">{c.failures_24h} ({Math.round((c.failures_24h / Math.max(c.messages_24h, 1)) * 100)}%)</span> : 0}</td><td className={cn(td, "tabular-nums")}>{c.p50_ms ? `${Math.round(c.p50_ms)} ms` : "—"}</td><td className={cn(td, "tabular-nums")}>{c.backlog}{c.oldest_queued && <span className="block text-muted">oldest {when(c.oldest_queued)}</span>}</td><td className={td}>{when(c.last_activity)}</td></tr>)}</tbody></Table></Card>
    </>}
  </>;
}

const layers: Record<string, number> = { interface: 0, service: 1, datastore: 2, orchestrator: 2, worker: 3, provider: 4, computer: 4, integration: 4, mcp: 4 };

function TopologyMap({ topology }: { topology: Topology }) {
  const columns = new Map<number, typeof topology.nodes>();
  topology.nodes.forEach((n) => { const layer = layers[n.kind] ?? 4; columns.set(layer, [...(columns.get(layer) ?? []), n]); });
  const width = 900, colWidth = width / 5, rowHeight = 64;
  const rows = Math.max(...[...columns.values()].map((c) => c.length), 1);
  const height = rows * rowHeight + 20;
  const place = new Map<string, { x: number; y: number }>();
  columns.forEach((nodes, layer) => nodes.forEach((n, i) => place.set(n.id, { x: layer * colWidth + colWidth / 2, y: (height - nodes.length * rowHeight) / 2 + i * rowHeight + rowHeight / 2 })));
  const color = (status: string) => status === "healthy" ? "var(--jv-ok)" : status === "down" ? "var(--jv-bad)" : status === "degraded" ? "var(--jv-warn)" : "var(--jv-muted)";
  return <div className="overflow-x-auto"><svg viewBox={`0 0 ${width} ${height}`} className="h-auto w-full min-w-[720px]" role="img" aria-label="System topology">
    {topology.edges.map((e) => { const a = place.get(e.from), b = place.get(e.to); if (!a || !b) return null; return <path key={`${e.from}-${e.to}`} d={`M ${a.x + 70} ${a.y} C ${(a.x + b.x) / 2} ${a.y}, ${(a.x + b.x) / 2} ${b.y}, ${b.x - 70} ${b.y}`} fill="none" stroke={color(e.status)} strokeWidth={1.5} strokeDasharray={e.status === "healthy" ? undefined : "4 4"} strokeOpacity={0.7}><title>{`${e.label}: ${e.status}`}</title></path>; })}
    {topology.nodes.map((n) => { const p = place.get(n.id)!; return <g key={n.id}><rect x={p.x - 70} y={p.y - 20} width={140} height={40} rx={8} fill="var(--jv-surface)" stroke={color(n.status)} strokeWidth={1.5} /><circle cx={p.x - 56} cy={p.y} r={4} fill={color(n.status)} /><text x={p.x - 46} y={p.y + 4} className="fill-ink text-[11px] font-medium">{n.label.length > 18 ? `${n.label.slice(0, 17)}…` : n.label}</text><title>{`${n.label} — ${n.status}: ${n.detail}`}</title></g>; })}
  </svg></div>;
}

/** Live system map: each component's health from a real check. */
export function TopologyPage() {
  const { data, error } = useResource(platform.topology, 15_000);
  const down = data?.nodes.filter((n) => n.status === "down").length ?? 0;
  return <>
    <PageHeader eyebrow="Control" title="Topology" description="Every component the control plane depends on, checked live: API, database, Temporal, workers polling the task queue, model providers, computers, and integrations." status={data ? (down ? `${down} down` : "all reachable") : undefined} statusSeverity={down ? "critical" : "safe"} />
    <Notice error={error} />
    {!data ? <Loading /> : <><Card className="mb-4"><CardContent><TopologyMap topology={data} /></CardContent></Card>
      <Card><Table><thead><tr><th className={th}>Component</th><th className={th}>Kind</th><th className={th}>Status</th><th className={th}>Detail</th></tr></thead><tbody>{data.nodes.map((n) => <tr key={n.id} className="border-t border-line"><td className={cn(td, "font-medium text-ink")}>{n.label}</td><td className={td}>{n.kind}</td><td className={td}><StatusBadge status={n.status} /></td><td className={td}>{n.detail}</td></tr>)}</tbody></Table></Card></>}
  </>;
}

export function Meter({ value, max, label: text }: { value: number; max: number; label: string }) {
  return <div className="grid gap-1"><div className="flex justify-between text-xs text-ink-2"><span>{text}</span><span className="tabular-nums">{value} / {max}</span></div><Progress value={(value / Math.max(max, 1)) * 100} tone={value / max > 0.8 ? "red" : value / max > 0.5 ? "amber" : "green"} label={text} /></div>;
}
