"use client";

import { useState } from "react";
import Link from "next/link";
import { Database, Download, Globe2, Plus, RefreshCw, ShieldCheck, Trash2, Wrench } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import type { MCPServer, ToolEntry } from "@/types/platform";
import { Empty, Loading, Notice, SeverityBadge, StatusBadge, Table, Toggle, field, label, td, th, useAction, useResource, when } from "./shared";

function PolicyControl({ tool, onSaved }: { tool: ToolEntry; onSaved: () => Promise<void> }) {
  const action = useAction(onSaved);
  const options = [["auto", "Enabled"], ...(tool.approvable ? [["approval", "Needs approval"]] : []), ...(tool.lockable ? [["disabled", "Disabled"]] : [])];
  if (!tool.lockable) return <span className="text-xs text-muted">Always on</span>;
  return <div className="grid gap-1"><select aria-label={`Policy for ${tool.name}`} className={cn(field, "h-8 w-40 text-xs")} value={tool.mode} disabled={action.busy !== ""} onChange={(event) => void action.run("mode", () => platform.setToolPolicy(tool.name, event.target.value, tool.note))}>{options.map(([value, text]) => <option key={value} value={value}>{text}</option>)}</select>{tool.requires_approval && <span className="text-[11px] text-warn">Always requires exact approval</span>}{action.error && <span className="text-[11px] text-bad">{action.error}</span>}</div>;
}

/** Every tool a run can grant, its policy, and the MCP servers registered
 *  for discovery. Tool Security reads the same records. */
export function ToolRegistryPage() {
  const { data, error, reload } = useResource(platform.tools, 30_000);
  const [kind, setKind] = useState("");
  const tools = (data?.tools ?? []).filter((t) => !kind || t.kind === kind);
  return <>
    <PageHeader eyebrow="Resources" title="Tool Registry" description="Every tool agents can be granted. Disable a tool to remove it from all new runs, or require approval for each call. Changes apply to runs started afterwards." />
    <Notice error={error} />
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-3">
        <MetricCard icon={Wrench} label="Tools" value={data.tools.length} caption={`${data.tools.filter((t) => t.mode === "disabled").length} disabled · ${data.tools.filter((t) => t.mode === "approval").length} gated`} />
        <MetricCard icon={ShieldCheck} label="Calls (30 d)" value={data.tools.reduce((sum, t) => sum + t.calls_30d, 0)} caption="Recorded tool results" />
        <MetricCard icon={Globe2} label="MCP servers" value={data.mcp_servers?.length ?? 0} caption="Registered for discovery" />
      </div>
      <Card><CardHeader><CardTitle>Runtime tools</CardTitle><select aria-label="Filter by kind" className={cn(field, "w-44")} value={kind} onChange={(event) => setKind(event.target.value)}><option value="">All kinds</option><option value="executive">Executive</option><option value="specialist">Specialist</option><option value="device">Computer</option><option value="provider">Provider</option></select></CardHeader>
        <Table><thead><tr><th className={th}>Tool</th><th className={th}>Kind</th><th className={th}>Risk</th><th className={th}>Granted to</th><th className={th}>Calls (30 d)</th><th className={th}>Policy</th></tr></thead>
          <tbody>{tools.map((tool) => <tr key={tool.name} className="border-t border-line"><td className={td}><b className="block font-mono text-ink">{tool.name}</b><span className="text-muted">{tool.description || tool.effect}</span></td><td className={td}>{tool.kind}</td><td className={td}><SeverityBadge severity={tool.risk === "high" ? "high" : tool.risk} /></td><td className={td}>{(tool.granted_to ?? []).join(", ") || "—"}</td><td className={cn(td, "tabular-nums")}>{tool.calls_30d}</td><td className={td}><PolicyControl tool={tool} onSaved={reload} /></td></tr>)}</tbody></Table></Card>
      <p className="mt-3 text-xs text-muted">Agents cannot call MCP tools yet; registered servers are inventoried and checked for drift on <Link className="font-semibold text-accent-text hover:underline" href="/mcp">MCP Security</Link>.</p>
    </>}
  </>;
}

function MCPServerCard({ server, onChanged }: { server: MCPServer; onChanged: () => Promise<void> }) {
  const action = useAction(onChanged);
  const tools = server.tools ?? [];
  const unpinned = tools.filter((t) => t.state === "new" || t.state === "drifted").map((t) => t.name);
  return <Card><CardHeader><div className="min-w-0"><CardTitle className="truncate">{server.name}</CardTitle><p className="mt-1 truncate font-mono text-xs text-muted">{server.url}</p><p className="mt-1 text-xs text-muted">{server.server_info?.serverInfo?.name ? `${server.server_info.serverInfo.name} ${server.server_info.serverInfo.version ?? ""} · ` : ""}discovered {when(server.last_discovered_at)}</p></div>
    <div className="flex flex-wrap justify-end gap-2"><StatusBadge status={server.status} /><Button variant="outline" disabled={action.busy !== ""} onClick={() => void action.run("discover", () => platform.discoverMCP(server.id))}><RefreshCw size={13} className={action.busy === "discover" ? "animate-spin" : ""} />Rediscover</Button>
      <Button variant="ghost" disabled={action.busy !== ""} onClick={() => void action.run("status", () => platform.setMCPServerStatus(server.id, server.status === "enabled" ? "disabled" : "enabled"))}>{server.status === "enabled" ? "Disable" : "Enable"}</Button></div></CardHeader>
    <CardContent className="grid gap-3">
      <Notice error={action.error || server.last_error} />
      {unpinned.length > 0 && <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-warn-line bg-warn-soft px-3 py-2 text-xs text-warn"><span>{unpinned.length} tool{unpinned.length === 1 ? " has" : "s have"} a contract you have not accepted.</span><Button variant="secondary" disabled={action.busy !== ""} onClick={() => void action.run("pin", () => platform.pinMCP(server.id, unpinned))}>Review done — pin all</Button></div>}
      {tools.length === 0 ? <p className="text-xs text-muted">No tools discovered.</p> : <Table><thead><tr><th className={th}>Tool</th><th className={th}>Contract</th><th className={th}>State</th><th className={th}><span className="sr-only">Actions</span></th></tr></thead>
        <tbody>{tools.map((tool) => <tr key={tool.name} className="border-t border-line"><td className={td}><b className="block font-mono text-ink">{tool.name}</b><span className="text-muted">{tool.description}</span></td><td className={cn(td, "font-mono text-[11px]")}>{tool.schema_hash.slice(0, 12)}{tool.pinned_hash && tool.pinned_hash !== tool.schema_hash && <span className="block text-bad">pinned {tool.pinned_hash.slice(0, 12)}</span>}</td><td className={td}><StatusBadge status={tool.state} /></td>
          <td className={cn(td, "text-right")}>{(tool.state === "new" || tool.state === "drifted") && <Button variant="ghost" disabled={action.busy !== ""} onClick={() => void action.run(tool.name, () => platform.pinMCP(server.id, [tool.name]))}>Pin</Button>}</td></tr>)}</tbody></Table>}
    </CardContent></Card>;
}

/** MCP registry with tool discovery and contract pinning: a changed tool
 *  description or schema is drift until a person accepts it. */
export function MCPPage() {
  const { data, error, reload } = useResource(platform.mcpServers, 60_000);
  const action = useAction(reload);
  const [form, setForm] = useState({ name: "", url: "" });
  const drifted = (data ?? []).flatMap((s) => s.tools ?? []).filter((t) => t.state === "drifted").length;
  return <>
    <PageHeader eyebrow="Resources" title="MCP Security" description="Register Model Context Protocol servers, discover their tools, and pin each tool's contract. A tool whose description or input schema changes after pinning is flagged as drift — the classic tool-poisoning signal." status={data ? (drifted ? `${drifted} drifted` : "no drift") : undefined} statusSeverity={drifted ? "critical" : "safe"} />
    <Notice error={error || action.error} notice={action.notice} />
    <Card className="mb-4"><CardHeader><CardTitle>Register a server</CardTitle></CardHeader><CardContent><form className="grid gap-2 md:grid-cols-[1fr_2fr_auto] md:items-end" onSubmit={(event) => { event.preventDefault(); void action.run("add", async () => { await platform.addMCPServer(form.name.trim(), form.url.trim()); setForm({ name: "", url: "" }); }, "Server registered and discovered."); }}>
      <label className={label}>Name<input required className={field} value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} /></label>
      <label className={label}>Streamable HTTP endpoint<input required className={field} type="url" placeholder="https://mcp.example.com/mcp" value={form.url} onChange={(event) => setForm({ ...form, url: event.target.value })} /></label>
      <Button type="submit" disabled={action.busy !== ""}><Plus size={13} />Register</Button></form>
      <p className="mt-2 text-xs text-muted">HTTPS is required except for localhost. Discovery runs through the organization&apos;s network rules. Agents do not call MCP tools; this registry inventories and watches them.</p></CardContent></Card>
    {!data ? <Loading /> : data.length === 0 ? <Empty title="No MCP servers registered" /> : <div className="grid gap-4">{data.map((server) => <MCPServerCard key={server.id} server={server} onChanged={reload} />)}</div>}
  </>;
}

const sensitivity: Record<string, "critical" | "warning" | "info"> = { secret: "critical", confidential: "warning", internal: "info" };

/** What the organization stores, by category, with JSON-lines export. */
export function DataPage() {
  const { data, error } = useResource(platform.data, 60_000);
  return <>
    <PageHeader eyebrow="Resources" title="Data" description="Everything stored for this organization, by category and sensitivity. Administrators can export any category as JSON lines; credential exports never include key material." />
    <Notice error={error} />
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-3">
        <MetricCard icon={Database} label="Records" value={data.reduce((sum, c) => sum + c.records, 0).toLocaleString("en-US")} caption={`${data.length} categories`} />
        <MetricCard icon={ShieldCheck} label="Confidential records" value={data.filter((c) => c.sensitivity !== "internal").reduce((sum, c) => sum + c.records, 0).toLocaleString("en-US")} caption="Conversations, model I/O, credentials" severity="warning" />
        <MetricCard icon={Download} label="Oldest record" value={(() => { const oldest = data.map((c) => c.oldest).filter(Boolean).sort()[0]; return oldest ? when(oldest) : "—"; })()} caption="No automatic retention purge" />
      </div>
      <Card><Table><thead><tr><th className={th}>Category</th><th className={th}>Sensitivity</th><th className={th}>Records</th><th className={th}>Oldest</th><th className={th}>Newest</th><th className={th}><span className="sr-only">Export</span></th></tr></thead>
        <tbody>{data.map((c) => <tr key={c.key} className="border-t border-line"><td className={cn(td, "font-medium text-ink")}>{c.label}</td><td className={td}><Badge severity={sensitivity[c.sensitivity]}>{c.sensitivity}</Badge></td><td className={cn(td, "tabular-nums")}>{c.records.toLocaleString("en-US")}</td><td className={td}>{when(c.oldest)}</td><td className={td}>{when(c.newest)}</td><td className={cn(td, "text-right")}>{c.records > 0 && <a className="inline-flex items-center gap-1 text-xs font-semibold text-accent-text hover:underline" href={platform.exportURL(c.key)} download><Download size={12} />Export</a>}</td></tr>)}</tbody></Table></Card>
    </>}
  </>;
}

/** Egress allowlist for every outbound call the control plane makes. */
export function NetworkAccessPage() {
  const network = useResource(platform.network, 60_000);
  const settings = useResource(platform.settings, 0);
  const reload = async () => { await network.reload(); await settings.reload(); };
  const action = useAction(reload);
  const [form, setForm] = useState({ host: "", note: "" });
  const data = network.data;
  return <>
    <PageHeader eyebrow="Resources" title="Network Access" description="Where the control plane and workers may connect: model providers, MCP servers, webhooks, and the vulnerability database. When enforced, any other host is refused and recorded as a finding." status={data ? (data.enforced ? "enforced" : "not enforced") : undefined} statusSeverity={data?.enforced ? "safe" : "warning"} />
    <Notice error={network.error || settings.error || action.error} notice={action.notice} />
    {!data || !settings.data ? <Loading /> : <div className="grid gap-4 xl:grid-cols-2">
      <Card><CardHeader><CardTitle>Allowlist</CardTitle></CardHeader><CardContent className="grid gap-3">
        <Toggle checked={data.enforced} disabled={action.busy !== "" || (!data.enforced && data.rules.length === 0)} onChange={(checked) => void action.run("enforce", () => platform.updateSettings({ ...settings.data!, egress_enforced: checked }), checked ? "Egress allowlist enforced." : "Egress allowlist off.")} label="Enforce the allowlist" description={data.rules.length === 0 ? "Add at least one host first." : "Blocks connections to hosts not listed below."} />
        <form className="grid gap-2 sm:grid-cols-[1fr_1fr_auto] sm:items-end" onSubmit={(event) => { event.preventDefault(); void action.run("add", async () => { await platform.addEgressRule(form.host.trim(), form.note.trim()); setForm({ host: "", note: "" }); }); }}>
          <label className={label}>Host<input required className={field} placeholder="api.openai.com or *.example.com" value={form.host} onChange={(event) => setForm({ ...form, host: event.target.value })} /></label>
          <label className={label}>Note<input className={field} value={form.note} onChange={(event) => setForm({ ...form, note: event.target.value })} /></label>
          <Button type="submit" disabled={action.busy !== ""}><Plus size={13} />Allow</Button></form>
        {data.rules.length === 0 ? <p className="text-xs text-muted">No hosts allowed yet.</p> : <ul className="divide-y divide-line rounded-md border border-line">{data.rules.map((rule) => <li key={rule.host} className="flex items-center justify-between gap-2 px-3 py-2 text-sm"><span><b className="font-mono text-ink">{rule.host}</b>{rule.note && <span className="ml-2 text-xs text-muted">{rule.note}</span>}</span><Button variant="ghost" aria-label={`Remove ${rule.host}`} disabled={action.busy !== ""} onClick={() => void action.run(rule.host, () => platform.removeEgressRule(rule.host))}><Trash2 size={13} /></Button></li>)}</ul>}
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Destinations in use</CardTitle></CardHeader><CardContent className="grid gap-2">{data.destinations.map((d) => <div key={d.host} className="flex items-center justify-between gap-3 rounded-md border border-line px-3 py-2"><span className="min-w-0"><b className="block truncate font-mono text-sm text-ink">{d.host}</b><span className="text-xs text-muted">{d.purpose}</span></span>
        <span className="flex shrink-0 items-center gap-2"><StatusBadge status={d.allowed ? "pass" : "fail"} label={d.allowed ? "allowed" : "blocked"} />{!d.allowed && <Button variant="outline" disabled={action.busy !== ""} onClick={() => void action.run(d.host, () => platform.addEgressRule(d.host, d.purpose))}>Allow</Button>}</span></div>)}</CardContent></Card>
    </div>}
  </>;
}
