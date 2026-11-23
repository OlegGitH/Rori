"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Check, Copy, Crosshair, Eye, EyeOff, KeyRound, Radar, ShieldCheck, Trash2, UserX } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { cyberguard, type AuthFailure, type CyberGuardOverview, type Honeytoken, type InvestigationTask, type Investigations, type ThreatHypothesis } from "@/services/cyberguard";
import { Empty, Loading, Notice, RefreshButton, SeverityBadge, Table, field, label, loadSignedInRole, td, textArea, th, useAction, useResource, when } from "@/features/platform/shared";

const kinds = ["application", "service", "endpoint", "database", "identity_provider", "repository"];
const words = (value: string) => value.replace(/_/g, " ");
const statusTone: Record<ThreatHypothesis["status"], "info" | "warning" | "critical" | "safe" | "inactive"> = { proposed: "info", under_review: "warning", supported: "critical", contradicted: "safe", expired: "inactive", unresolved: "inactive" };
const openCount = (findings: CyberGuardOverview["findings"], kind: string) => Object.values(findings[kind] ?? {}).reduce((sum,count)=>sum+count,0);

export function CyberGuardPage() {
  const overview = useResource(cyberguard.overview, 30_000);
  const failures = useResource(() => cyberguard.authFailures(24), 60_000);
  const [role, setRole] = useState("");
  useEffect(() => { let active = true; loadSignedInRole("").then((value) => { if (active) setRole(value); }).catch(() => undefined); return () => { active = false; }; }, []);
  const canWrite = role === "admin" || role === "operator";
 const data = overview.data;
  const covered = data?.techniques.filter((t) => t.covered).length ?? 0;
  const securityOpen = data ? openCount(data.findings, "identity") + openCount(data.findings, "authority") + openCount(data.findings, "honeytoken") : 0;
  const activeHoney = data?.honeytokens.filter((h) => !h.revoked_at) ?? [];
  const trips = activeHoney.reduce((sum, h) => sum + h.trips, 0);
  const reload = async () => { await Promise.all([overview.reload(), failures.reload()]); };

  return <>
    <PageHeader eyebrow="Security" title="CyberGuard" description="What Rori can see of an attack, what it cannot, and what it expects next. Detection here is rule-based and runs without a model; the Investigator reads a frozen project or case evidence bundle." status={data ? `${covered} of ${data.techniques.length} rule mappings available` : undefined} actions={<RefreshButton onClick={() => void reload()} />} />
    <Notice error={overview.error || failures.error} />
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard icon={UserX} label="Refused sign-ins, 24h" value={data.auth_failures_24h} severity={data.auth_failures_24h >= 20 ? "warning" : "safe"} caption={data.unattributed_24h === undefined ? "Attributed to this organization" : `${data.unattributed_24h} more not attributable to any organization`} />
        <MetricCard icon={KeyRound} label="Honeytokens" value={activeHoney.length} severity={trips ? "critical" : "safe"} caption={trips ? `${trips} use${trips === 1 ? "" : "s"} recorded: someone copied a decoy` : "Decoys planted; none used"} />
        <MetricCard icon={ShieldCheck} label="Identity and authority findings" value={securityOpen} severity={securityOpen ? "warning" : "safe"} caption={`Last sentinel scan ${when(data.last_scan)}`} />
        <MetricCard icon={data.egress_enforced ? Eye : EyeOff} label="Rori context / egress policy" value={data.firewall_mode} severity={data.firewall_mode === "off" || !data.egress_enforced ? "warning" : "safe"} caption={data.egress_enforced ? "Egress allowlist enforced" : "Egress allowlist not enforced"} />
      </div>
      <p className="mb-4 rounded-md border border-line bg-panel p-3 text-xs text-muted">Open the separate <a className="font-semibold text-accent-text underline" href="http://127.0.0.1:3900" target="_blank" rel="noreferrer">CyberGuard workspace</a> for observed events, frozen cases, collectors, patterns and human-approved protection. Enrollment alone does not establish coverage. <Link className="underline" href="/docs/cyberguard">Setup and recovery guide</Link>.</p>
 <div className="grid gap-4 xl:grid-cols-2">
        <Coverage techniques={data.techniques} />
        <fieldset disabled={!canWrite} className="m-0 min-w-0 border-0 p-0"><Investigator /></fieldset>
        <fieldset disabled={!canWrite} className="m-0 min-w-0 border-0 p-0"><Assets data={data} reload={reload} /></fieldset>
        <Honeytokens items={data.honeytokens} admin={role === "admin"} reload={reload} />
        <fieldset disabled={!canWrite} className="m-0 min-w-0 border-0 p-0"><Hypotheses data={data} reload={reload} /></fieldset>
        {failures.error ? <p role="status" className="text-warn">Refused sign-ins unavailable; no clean state can be inferred.</p> : <RefusedSignIns items={failures.data ?? []} />}
      </div>
    </>}
  </>;
}

function Coverage({ techniques }: { techniques: CyberGuardOverview["techniques"] }) {
  return <Card className="min-w-0"><CardHeader><div><CardTitle className="flex items-center gap-2"><Radar size={15} />Detection capability map</CardTitle><p className="mt-1 text-xs text-muted">Rule mappings describe capabilities, not verified live protection. Disconnected collectors provide no telemetry. No alerts is not evidence of no attacks.</p></div></CardHeader>
    <CardContent><Table><thead><tr><th className={th}>Technique</th><th className={th}>Tactic</th><th className={th}>Rule mapping</th></tr></thead><tbody>
      {techniques.map((t) => <tr key={t.id} className="border-t border-line"><td className={td}><b className="text-ink">{t.id}</b> {t.name}</td><td className={td}>{t.tactic}</td><td className={td}>{t.covered ? <span className="font-mono text-[11px]">{t.rules.join(", ")}</span> : <span className="text-warn"><Badge severity="warning">blind</Badge> {t.note}</span>}</td></tr>)}
    </tbody></Table></CardContent></Card>;
}

function Investigator() {
  const [projectID, setProjectID] = useState("");
  const [agentID, setAgentID] = useState("");
  const [note, setNote] = useState("");
  const [assigned, setAssigned] = useState<InvestigationTask | null>(null);
  const loadInvestigations = useCallback(() => projectID ? cyberguard.investigations(projectID) : Promise.resolve({ tasks: [], agents: [] } as Investigations), [projectID]);
  const investigations = useResource(loadInvestigations, 30_000);
  const action = useAction(investigations.reload);
  useEffect(() => {
    let active = true;
    fetch("/api/control-plane/projects", { cache: "no-store" }).then((r) => r.json()).then((list: Array<{ id: string; title: string }>) => {
      if (!active || !Array.isArray(list)) return;
      const project = list.find((p) => p.title === "Rori CyberGuard") ?? list[0];
      if (project) setProjectID(project.id);
    }).catch(() => undefined);
    return () => { active = false; };
  }, []);
  const agents = investigations.data?.agents ?? [];
  const tasks = investigations.data?.tasks ?? [];
  const assign = (event: FormEvent) => { event.preventDefault(); void action.run("assign", async () => { setAssigned(await cyberguard.assignInvestigation(projectID, agentID, note)); setNote(""); }); };
  return <Card className="min-w-0"><CardHeader><div><CardTitle className="flex items-center gap-2"><Crosshair size={15} />Investigator</CardTitle><p className="mt-1 text-xs text-muted">An investigation is an Alien task. A registered external agent with access to this project claims it with its own token, reads this organization&apos;s evidence read-only through the guest protocol, and files a report that waits for your review. No model runs inside Rori for it, so it works without a connected provider.</p></div></CardHeader>
    <CardContent>
      <Notice error={investigations.error || action.error} />
      {assigned && <p className="mb-3 rounded-md border border-ok-line bg-ok-soft p-3 text-xs text-ok">Assigned {assigned.ref}. The agent must claim it; follow it in <Link className="font-semibold underline" href={`/alien-agents#task=${assigned.id}`}>Alien Agents</Link>.</p>}
      <form onSubmit={assign} className="grid gap-3 md:grid-cols-[1fr_1fr_auto]">
        <label className={label}>Alien agent<select required className={field} value={agentID} onChange={(e) => setAgentID(e.target.value)} disabled={!agents.length}><option value="">{agents.length ? "Choose an agent…" : "No registered agent has access to this project"}</option>{agents.map((a) => <option key={a.id} value={a.id}>{a.ref} · {a.name}</option>)}</select></label>
        <label className={label}>Focus (optional)<input className={field} value={note} maxLength={2000} onChange={(e) => setNote(e.target.value)} placeholder="e.g. the burst from 203.0.113.9" /></label>
        <div className="flex items-end"><Button type="submit" disabled={!!action.busy || !agentID}><Crosshair size={14} />Assign investigation</Button></div>
      </form>
      {tasks.length > 0 && <Table className="mt-4"><thead><tr><th className={th}>Investigation</th><th className={th}>Status</th><th className={th}>Agent</th><th className={th}>Created</th></tr></thead><tbody>
        {tasks.map((t) => <tr key={t.id} className="border-t border-line"><td className={td}><Link className="font-semibold text-accent-text underline" href={`/alien-agents#task=${t.id}`}>{t.ref}</Link> {t.title}</td><td className={td}><Badge severity={t.status === "awaiting_review" ? "warning" : t.status === "accepted" ? "safe" : t.status === "running" ? "info" : "inactive"}>{words(t.status)}</Badge></td><td className={`${td} font-mono`}>{agents.find((a) => a.id === t.agent_id)?.ref ?? t.agent_id.slice(0, 8)}</td><td className={`${td} whitespace-nowrap`}>{when(t.created_at)}</td></tr>)}
      </tbody></Table>}
      <p className="mt-3 text-[11px] text-muted">Register agents and grant them this project under Alien Agents. The agent reads evidence with <code>alien-agent.py evidence &lt;task id&gt;</code> or <code>GET /v1/alien/tasks/&#123;id&#125;/evidence</code>.</p>
    </CardContent></Card>;
}

function Assets({ data, reload }: { data: CyberGuardOverview; reload: () => Promise<void> }) {
  const action = useAction(reload);
  const [form, setForm] = useState({ name: "", kind: "application", url: "", version: "", exposure: "private" as const, telemetry: [] as string[] });
  const submit = (event: FormEvent) => { event.preventDefault(); void action.run("create", async () => { await cyberguard.createAsset(form); setForm({ name: "", kind: "application", url: "", version: "", exposure: "private", telemetry: [] }); }); };
  const toggle = (kind: string) => setForm((f) => ({ ...f, telemetry: f.telemetry.includes(kind) ? f.telemetry.filter((t) => t !== kind) : [...f.telemetry, kind] }));
  return <Card className="min-w-0"><CardHeader><div><CardTitle>Protected assets</CardTitle><p className="mt-1 text-xs text-muted">Enrollment is inventory, not evidence of live coverage. Expected telemetry describes intended sensor classes; actual deliveries and freshness appear under Connections in the CyberGuard workspace.</p></div></CardHeader>
    <CardContent><Notice error={action.error} />
      {data.assets.length === 0 ? <Empty title="No assets enrolled">Enroll the applications and services CyberGuard should cover.</Empty> : <Table><thead><tr><th className={th}>Asset</th><th className={th}>Exposure</th><th className={th}>Telemetry</th><th className={th}><span className="sr-only">Actions</span></th></tr></thead><tbody>
        {data.assets.map((a) => <tr key={a.id} className="border-t border-line"><td className={td}><b className="text-ink">{a.name}</b> <span className="text-muted">{a.ref} · {words(a.kind)}{a.version ? ` · v${a.version}` : ""}</span>{a.url && <span className="block truncate font-mono text-[11px] text-muted">{a.url}</span>}</td>
          <td className={td}><Badge severity={a.exposure === "public" ? "warning" : a.exposure === "invited" ? "info" : "safe"}>{a.exposure}</Badge>{a.status === "retired" && <Badge className="ml-1" severity="inactive">retired</Badge>}</td>
          <td className={td}>{a.telemetry.length ? a.telemetry.map(words).join(", ") : <span className="text-warn">none</span>}</td>
          <td className={`${td} whitespace-nowrap text-right`}>{a.status === "active" ? <Button variant="ghost" disabled={!!action.busy} onClick={() => void action.run(a.id, () => cyberguard.updateAsset(a.id, { status: "retired" }))}>Retire</Button> : <Button variant="ghost" disabled={!!action.busy} aria-label={`Remove ${a.name}`} onClick={() => void action.run(a.id, () => cyberguard.removeAsset(a.id))}><Trash2 size={13} /></Button>}</td></tr>)}
      </tbody></Table>}
      <form onSubmit={submit} className="mt-4 grid gap-3 md:grid-cols-2">
        <label className={label}>Name<input required className={field} value={form.name} maxLength={120} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
        <label className={label}>Kind<select className={field} value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}>{kinds.map((k) => <option key={k} value={k}>{words(k)}</option>)}</select></label>
        <label className={label}>Address (http or https)<input className={field} value={form.url} maxLength={500} onChange={(e) => setForm({ ...form, url: e.target.value })} /></label>
        <label className={label}>Version<input className={field} value={form.version} maxLength={64} onChange={(e) => setForm({ ...form, version: e.target.value })} /></label>
        <label className={label}>Exposure<select className={field} value={form.exposure} onChange={(e) => setForm({ ...form, exposure: e.target.value as typeof form.exposure })}><option value="private">private</option><option value="invited">invited</option><option value="public">public</option></select></label>
        <fieldset className="text-xs"><legend className="mb-1 font-medium text-ink-2">Expected telemetry</legend><div className="flex flex-wrap gap-3">{data.telemetry_kinds.map((kind) => <label key={kind} className="flex items-center gap-1"><input type="checkbox" checked={form.telemetry.includes(kind)} onChange={() => toggle(kind)} />{words(kind)}</label>)}</div></fieldset>
        <div className="md:col-span-2"><Button type="submit" disabled={!!action.busy}>Enroll asset</Button></div>
      </form>
    </CardContent></Card>;
}

function Honeytokens({ items, admin, reload }: { items: Honeytoken[]; admin: boolean; reload: () => Promise<void> }) {
  const action = useAction(reload);
  const [form, setForm] = useState({ label: "", placement: "" });
  const [planted, setPlanted] = useState<Honeytoken | null>(null);
  const [copied, setCopied] = useState(false);
  const submit = (event: FormEvent) => { event.preventDefault(); void action.run("plant", async () => { setPlanted(await cyberguard.plantHoneytoken(form.label, form.placement)); setForm({ label: "", placement: "" }); }); };
  return <Card className="min-w-0"><CardHeader><div><CardTitle className="flex items-center gap-2"><KeyRound size={15} />Honeytokens</CardTitle><p className="mt-1 text-xs text-muted">A decoy that looks like a personal token and grants nothing. Plant it where a real secret would sit; any use proves that place was read, opens an incident and records where from.</p></div></CardHeader>
    <CardContent><Notice error={action.error} />
      {planted?.token && <div className="mb-3 rounded-md border border-warn-line bg-warn-soft p-3 text-xs"><b className="text-warn">Copy the decoy now; it is shown once.</b><div className="mt-2 flex gap-2"><code className="min-w-0 flex-1 overflow-x-auto rounded border border-warn-line bg-surface p-2">{planted.token}</code><Button variant="outline" onClick={() => void navigator.clipboard.writeText(planted.token ?? "").then(() => { setCopied(true); setTimeout(() => setCopied(false), 1500); }).catch(() => undefined)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? "Copied" : "Copy"}</Button><Button variant="ghost" onClick={() => setPlanted(null)}>Done</Button></div></div>}
      {items.length === 0 ? <Empty title="No decoys planted">{admin ? "Plant one below." : "An administrator can plant one."}</Empty> : <Table><thead><tr><th className={th}>Decoy</th><th className={th}>Planted at</th><th className={th}>Uses</th><th className={th}><span className="sr-only">Actions</span></th></tr></thead><tbody>
        {items.map((h) => <tr key={h.id} className="border-t border-line"><td className={td}><b className="text-ink">{h.label}</b> <span className="text-muted">{h.ref}</span>{h.revoked_at && <Badge className="ml-1" severity="inactive">revoked</Badge>}</td><td className={td}>{h.placement || "—"}</td><td className={td}>{h.trips ? <span className="font-semibold text-bad">{h.trips}, last {when(h.last_tripped_at)}</span> : "0"}</td>
          <td className={`${td} text-right`}>{admin && !h.revoked_at && <Button variant="ghost" disabled={!!action.busy} onClick={() => void action.run(h.id, () => cyberguard.revokeHoneytoken(h.id))}>Revoke</Button>}</td></tr>)}
      </tbody></Table>}
      {admin && <form onSubmit={submit} className="mt-4 grid gap-3 md:grid-cols-[1fr_1fr_auto]">
        <label className={label}>Label<input required className={field} value={form.label} maxLength={120} placeholder="decoy in CI secrets" onChange={(e) => setForm({ ...form, label: e.target.value })} /></label>
        <label className={label}>Where you will plant it<input className={field} value={form.placement} maxLength={500} placeholder="GitHub Actions secret RORI_TOKEN" onChange={(e) => setForm({ ...form, placement: e.target.value })} /></label>
        <div className="flex items-end"><Button type="submit" disabled={!!action.busy}>Plant decoy</Button></div>
      </form>}
    </CardContent></Card>;
}

function Hypotheses({ data, reload }: { data: CyberGuardOverview; reload: () => Promise<void> }) {
  const action = useAction(reload);
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState<{ title: string; horizon_days: 7 | 30 | 90; fields: Record<string, string> }>({ title: "", horizon_days: 30, fields: {} });
  const submit = (event: FormEvent) => { event.preventDefault(); void action.run("create", async () => { await cyberguard.createHypothesis(form); setForm({ title: "", horizon_days: 30, fields: {} }); setOpen(false); }); };
  const next: Record<string, ThreatHypothesis["status"][]> = { proposed: ["under_review", "contradicted"], under_review: ["supported", "contradicted", "unresolved"], supported: ["contradicted", "under_review"], contradicted: ["under_review"], expired: ["under_review"], unresolved: ["under_review"] };
  return <Card className="min-w-0 xl:col-span-2"><CardHeader><div><CardTitle>Threat hypotheses</CardTitle><p className="mt-1 text-xs text-muted">What could happen next, with a horizon, a review date and an expiry. A supported hypothesis is still not an incident; an expired one is closed so it never reads as current.</p></div><Button variant="outline" onClick={() => setOpen(!open)}>{open ? "Close" : "Record hypothesis"}</Button></CardHeader>
    <CardContent><Notice error={action.error} />
      {open && <form onSubmit={submit} className="mb-4 grid gap-3 rounded-md border border-line bg-surface-2 p-4 md:grid-cols-2">
        <label className={`${label} md:col-span-2`}>Title<input required className={field} value={form.title} maxLength={200} onChange={(e) => setForm({ ...form, title: e.target.value })} /></label>
        <label className={label}>Horizon<select className={field} value={form.horizon_days} onChange={(e) => setForm({ ...form, horizon_days: Number(e.target.value) as 7 | 30 | 90 })}><option value={7}>7 days</option><option value={30}>30 days</option><option value={90}>90 days</option></select></label>
        {data.hypothesis_fields.map((key) => <label key={key} className={`${label} ${key === "sequence" || key === "preconditions" ? "md:col-span-2" : ""}`}>{words(key)}<textarea className={textArea} value={form.fields[key] ?? ""} maxLength={4000} onChange={(e) => setForm({ ...form, fields: { ...form.fields, [key]: e.target.value } })} /></label>)}
        <div className="md:col-span-2"><Button type="submit" disabled={!!action.busy}>Save hypothesis</Button></div>
      </form>}
      {data.hypotheses.length === 0 ? <Empty title="No hypotheses yet">Record what you expect, or run the Investigator and record what survives review.</Empty> : <div className="grid gap-3">{data.hypotheses.map((h) => <HypothesisRow key={h.id} item={h} busy={!!action.busy} transitions={next[h.status] ?? []} onStatus={(status) => void action.run(h.id, () => cyberguard.updateHypothesis(h.id, { status,expected_revision:h.revision }))} />)}</div>}
    </CardContent></Card>;
}

function HypothesisRow({ item, transitions, onStatus, busy }: { item: ThreatHypothesis; transitions: ThreatHypothesis["status"][]; onStatus: (status: ThreatHypothesis["status"]) => void; busy: boolean }) {
  const [open, setOpen] = useState(false);
  return <article className="rounded-md border border-line p-3 text-xs">
    <div className="flex flex-wrap items-center gap-2"><Badge severity={statusTone[item.status]}>{words(item.status)}</Badge><b className="text-sm text-ink">{item.title}</b><span className="text-muted">{item.ref} · {item.horizon_days}-day horizon · review {when(item.review_at)} · expires {when(item.expires_at)} · rev {item.revision}</span>
      <button type="button" className="ml-auto text-accent-text underline" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? "Hide" : "Details"}</button></div>
    {open && <dl className="mt-3 grid gap-2 md:grid-cols-2">{Object.entries(item.fields).filter(([, v]) => v).map(([k, v]) => <div key={k}><dt className="font-semibold uppercase tracking-wide text-[10px] text-muted">{words(k)}</dt><dd className="whitespace-pre-wrap text-ink-2">{v}</dd></div>)}</dl>}
    {transitions.length > 0 && <div className="mt-2 flex flex-wrap gap-2">{transitions.map((status) => <Button key={status} variant="ghost" disabled={busy} onClick={() => onStatus(status)}>Mark {words(status)}</Button>)}</div>}
  </article>;
}

function RefusedSignIns({ items }: { items: AuthFailure[] }) {
  return <Card className="min-w-0 xl:col-span-2"><CardHeader><div><CardTitle>Refused sign-ins, last 24 hours</CardTitle><p className="mt-1 text-xs text-muted">Only failures attributable to this organization&apos;s tokens appear. The hint identifies a token without revealing it; twenty failures from one address in an hour become a finding.</p></div></CardHeader>
    <CardContent>{items.length === 0 ? <Empty title="No refused sign-ins">Nothing presented an expired, revoked or decoy token of this organization.</Empty> : <Table><thead><tr><th className={th}>When</th><th className={th}>Address</th><th className={th}>Method</th><th className={th}>Token hint</th><th className={th}>Path</th><th className={th}>Reason</th></tr></thead><tbody>
      {items.slice(0, 100).map((f) => <tr key={f.id} className="border-t border-line"><td className={`${td} whitespace-nowrap`}>{when(f.created_at)}</td><td className={`${td} font-mono`}>{f.remote_ip}</td><td className={td}>{f.method === "honeytoken" ? <SeverityBadge severity="critical" /> : f.method}</td><td className={`${td} font-mono`}>{f.token_hint || "—"}</td><td className={`${td} font-mono`}>{f.path}</td><td className={td}>{f.reason}</td></tr>)}
    </tbody></Table>}</CardContent></Card>;
}
