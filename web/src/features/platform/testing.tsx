"use client";

import { useState } from "react";
import Link from "next/link";
import { Bug, CircleDollarSign, FlaskConical, Play, Square, TestTubeDiagonal } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { cn } from "@/lib/utils";
import { modelService } from "@/services/models";
import { platform } from "@/services/platform";
import type { Projection, SimulationResult } from "@/types/platform";
import { Empty, Loading, Notice, StatusBadge, Table, field, label, td, textArea, th, useAction, useResource, usd, when } from "./shared";

const observationLabels: Record<string, string> = { faults_injected: "Faults injected", attempts_on_target: "Attempts on target", failovers: "Failovers", parked_steps: "Parked steps", completed_calls: "Completed calls" };

/** Real, time-boxed faults: while a drill is active the runtime treats its
 *  target as down, so failover and parking are exercised end to end. */
export function ChaosPage() {
  const { data, error, reload } = useResource(platform.drills, 10_000);
  const models = useResource(modelService.overview, 0);
  const action = useAction(reload);
  const [form, setForm] = useState({ kind: "route_outage", target: "", hypothesis: "Runs fail over to the next route and finish without human help.", minutes: 10 });
  const routes = (models.data?.profiles ?? []).filter((p) => p.mode !== "disabled");
  const providers = [...new Set(routes.map((p) => p.provider))];
  const targets = form.kind === "route_outage" ? routes.map((p) => p.reference) : providers;
  const active = data?.filter((d) => d.status === "active") ?? [];
  return <>
    <PageHeader eyebrow="Testing" title="Chaos" description="Take a model route or a whole provider down for a fixed time and watch the system recover. Drills affect real runs, end on their own, and can be aborted at any moment." status={active.length ? `${active.length} drill active` : undefined} statusSeverity="critical" />
    <Notice error={error || models.error || action.error} notice={action.notice} />
    <Card className="mb-4"><CardHeader><CardTitle>Start a drill</CardTitle><Bug size={15} className="text-muted" /></CardHeader><CardContent className="grid gap-3">
      <div className="grid gap-2 md:grid-cols-[12rem_1fr_8rem] md:items-end">
        <label className={label}>Fault<select className={field} value={form.kind} onChange={(event) => setForm({ ...form, kind: event.target.value, target: "" })}><option value="route_outage">Model route outage</option><option value="provider_outage">Provider outage</option></select></label>
        <label className={label}>Target<select className={field} value={form.target} onChange={(event) => setForm({ ...form, target: event.target.value })}><option value="">Choose…</option>{targets.map((t) => <option key={t} value={t}>{t}</option>)}</select></label>
        <label className={label}>Minutes<input className={field} type="number" min={1} max={120} value={form.minutes} onChange={(event) => setForm({ ...form, minutes: Number(event.target.value) })} /></label>
      </div>
      <label className={label}>Hypothesis<textarea className={cn(textArea, "min-h-16")} value={form.hypothesis} onChange={(event) => setForm({ ...form, hypothesis: event.target.value })} /></label>
      <Button className="w-fit" variant="danger" disabled={!form.target || action.busy !== ""} onClick={() => { if (!window.confirm(`Take ${form.target} down for ${form.minutes} minutes? Live runs will be affected.`)) return; void action.run("start", () => platform.startDrill(form.kind, form.target, form.hypothesis, form.minutes), "Drill started."); }}><Play size={13} />Start drill</Button>
    </CardContent></Card>
    {!data ? <Loading /> : data.length === 0 ? <Empty title="No drills yet" /> : <div className="grid gap-3">{data.map((drill) => <Card key={drill.id}><CardContent className="grid gap-3">
      <div className="flex flex-wrap items-start justify-between gap-3"><div><div className="flex flex-wrap items-center gap-2"><b className="text-sm font-semibold text-ink">{drill.ref}</b><span className="text-sm text-ink-2">{drill.kind === "route_outage" ? "Route outage" : "Provider outage"} · <span className="font-mono">{drill.target}</span></span><StatusBadge status={drill.status} /></div><p className="mt-1 text-xs text-muted">{drill.hypothesis}</p><p className="mt-1 text-xs text-muted">Started {when(drill.starts_at)} by {drill.created_by} · {drill.status === "active" ? `ends ${when(drill.ends_at)}` : drill.aborted_at ? `aborted ${when(drill.aborted_at)}` : `ended ${when(drill.ends_at)}`}</p></div>
        {drill.status === "active" && <Button variant="outline" disabled={action.busy !== ""} onClick={() => void action.run(drill.id, () => platform.abortDrill(drill.id), "Drill aborted; the target is back in service.")}><Square size={13} />Abort</Button>}</div>
      <dl className="grid grid-cols-2 gap-2 sm:grid-cols-5">{Object.entries(observationLabels).map(([key, text]) => <div key={key} className="rounded-md bg-surface-2 px-3 py-2"><dt className="text-[10px] font-semibold uppercase tracking-wide text-muted">{text}</dt><dd className="mt-0.5 text-lg font-semibold tabular-nums text-ink">{drill.observations?.[key] ?? 0}</dd></div>)}</dl>
    </CardContent></Card>)}</div>}
  </>;
}

/** A mirror of the live configuration with invariants checked against it. */
export function DigitalTwinPage() {
  const { data, error } = useResource(platform.twin, 30_000);
  const failing = data?.checks.filter((c) => c.status === "fail").length ?? 0;
  const warning = data?.checks.filter((c) => c.status === "warn").length ?? 0;
  return <>
    <PageHeader eyebrow="Testing" title="Digital Twin" description="A copy of the live configuration — routing policy, model health, budgets, autonomy limits, tool policies, network rules — checked against the invariants a safe deployment must hold." status={data ? (failing ? `${failing} failing` : warning ? `${warning} warnings` : "all invariants hold") : undefined} statusSeverity={failing ? "critical" : warning ? "warning" : "safe"} actions={<Link href="/simulations"><Button variant="outline">Simulate a change</Button></Link>} />
    <Notice error={error} />
    {!data ? <Loading /> : <div className="grid gap-4 xl:grid-cols-[2fr_1fr]">
      <Card><CardHeader><CardTitle>Invariants</CardTitle></CardHeader><CardContent className="grid gap-2">{data.checks.map((check) => <div key={check.key} className="grid gap-1 rounded-md border border-line px-3 py-2.5 sm:grid-cols-[1fr_auto]"><div><b className="block text-sm font-medium text-ink">{check.title}</b><span className="text-xs text-ink-2">{check.detail}</span>{check.action && <span className="mt-1 block text-xs text-accent-text">{check.action}</span>}</div><StatusBadge status={check.status} /></div>)}</CardContent></Card>
      <div className="grid h-fit gap-4">
        <Card><CardHeader><CardTitle>Mirrored state</CardTitle></CardHeader><CardContent className="grid gap-2 text-sm">
          {[["Routing policy", data.policy_version ? `version ${data.policy_version}` : "none published"], ["Model routes", `${data.profiles?.length ?? 0}`], ["Connected providers", Object.keys(data.providers).join(", ") || "none"], ["Memory firewall", data.settings.firewall_mode], ["Egress allowlist", data.settings.egress_enforced ? "enforced" : "off"], ["Jobs per run", String(data.settings.max_jobs)]].map(([k, v]) => <div key={k} className="flex justify-between gap-3"><span className="text-muted">{k}</span><b className="text-right font-medium text-ink">{v}</b></div>)}
        </CardContent></Card>
        <Card><CardHeader><CardTitle>Spend, last 7 days</CardTitle></CardHeader><CardContent className="grid gap-1.5">{data.spend.map((day) => { const max = Math.max(...data.spend.map((d) => d.usd), 0.0001); return <div key={day.day} className="grid grid-cols-[5.5rem_1fr_4.5rem] items-center gap-2 text-xs"><span className="text-muted">{day.day.slice(5)}</span><div className="h-2 rounded-full bg-surface-3"><div className="h-2 rounded-full bg-accent" style={{ width: `${(day.usd / max) * 100}%` }} /></div><span className="text-right tabular-nums text-ink-2">{usd(day.usd)}</span></div>; })}</CardContent></Card>
      </div>
    </div>}
  </>;
}

function ProjectionCard({ title, projection, baseline }: { title: string; projection: Projection; baseline?: Projection }) {
  const delta = baseline ? projection.daily_spend_usd - baseline.daily_spend_usd : 0;
  return <Card><CardHeader><CardTitle>{title}</CardTitle>{projection.fits_daily_limit === false && <Badge severity="critical">exceeds daily limit</Badge>}</CardHeader><CardContent className="grid gap-3">
    <div className="grid grid-cols-2 gap-2"><div className="rounded-md bg-surface-2 px-3 py-2"><span className="text-[10px] font-semibold uppercase tracking-wide text-muted">Daily spend</span><b className="block text-lg tabular-nums text-ink">{usd(projection.daily_spend_usd)}</b>{baseline && <span className={cn("text-xs", delta > 0 ? "text-bad" : delta < 0 ? "text-ok" : "text-muted")}>{delta === 0 ? "no change" : `${delta > 0 ? "+" : "−"}${usd(Math.abs(delta))}`}</span>}</div><div className="rounded-md bg-surface-2 px-3 py-2"><span className="text-[10px] font-semibold uppercase tracking-wide text-muted">Monthly</span><b className="block text-lg tabular-nums text-ink">{usd(projection.monthly_spend_usd)}</b></div></div>
    <div className="grid gap-1 text-xs">{Object.entries(projection.cost_per_run_usd).map(([tier, cost]) => <div key={tier} className="flex justify-between"><span className="text-muted">{tier} run</span><span className="tabular-nums text-ink-2">{usd(cost)}</span></div>)}</div>
    {(projection.broken_slots?.length ?? 0) > 0 && <p className="rounded-md border border-bad-line bg-bad-soft px-3 py-2 text-xs text-bad">No usable route for: {projection.broken_slots!.join(", ")}</p>}
    <details className="text-xs"><summary className="cursor-pointer text-ink-2">Primary route per slot</summary><ul className="mt-2 grid gap-1">{Object.entries(projection.primaries).map(([slot, route]) => <li key={slot} className="flex justify-between gap-2"><span className="text-muted">{slot}</span><span className="font-mono text-ink-2">{route}</span></li>)}</ul></details>
  </CardContent></Card>;
}

/** What-if planning on the twin: replan routes under a change and compare
 *  cost and coverage with today. Nothing live changes. */
export function SimulationsPage() {
  const models = useResource(modelService.overview, 0);
  const action = useAction();
  const [disabled, setDisabled] = useState<string[]>([]);
  const [preferred, setPreferred] = useState("");
  const [runs, setRuns] = useState(40);
  const [limit, setLimit] = useState("");
  const [result, setResult] = useState<SimulationResult | null>(null);
  const routes = (models.data?.profiles ?? []).map((p) => p.reference);
  const simulate = () => action.run("simulate", async () => setResult(await platform.simulate({ disabled_routes: disabled, preferred_route: preferred, runs_per_day: runs, daily_limit_usd: limit === "" ? null : Number(limit) })));
  return <>
    <PageHeader eyebrow="Testing" title="Simulations" description="Ask what happens if a route disappears, a model becomes preferred, or traffic grows. The steward replans on the digital twin using your real prices and measured calls per run; nothing live changes." />
    <Notice error={models.error || action.error} />
    <div className="grid gap-4 xl:grid-cols-[360px_1fr]">
      <Card className="h-fit"><CardHeader><CardTitle>Scenario</CardTitle><FlaskConical size={15} className="text-muted" /></CardHeader><CardContent className="grid gap-3">
        <label className={label}>Runs per day<input className={field} type="number" min={0} max={100000} value={runs} onChange={(event) => setRuns(Number(event.target.value))} /></label>
        <label className={label}>Daily limit (USD, optional)<input className={field} inputMode="decimal" value={limit} onChange={(event) => setLimit(event.target.value)} /></label>
        <label className={label}>Prefer route<select className={field} value={preferred} onChange={(event) => setPreferred(event.target.value)}><option value="">Steward&apos;s choice</option>{routes.map((r) => <option key={r} value={r}>{r}</option>)}</select></label>
        <fieldset className="grid gap-1"><legend className="mb-1 text-xs font-medium text-ink-2">Take routes away</legend><div className="grid max-h-56 gap-1 overflow-auto rounded-md border border-line p-2">{routes.length === 0 ? <span className="text-xs text-muted">No model routes known.</span> : routes.map((r) => <label key={r} className="flex items-center gap-2 font-mono text-xs text-ink-2"><input type="checkbox" checked={disabled.includes(r)} onChange={(event) => setDisabled(event.target.checked ? [...disabled, r] : disabled.filter((x) => x !== r))} />{r}</label>)}</div></fieldset>
        <Button onClick={() => void simulate()} disabled={action.busy !== ""}><Play size={13} />Run simulation</Button>
      </CardContent></Card>
      {!result ? <Empty title="No simulation yet">Choose a change and run it. Results compare the scenario with today&apos;s plan at the same traffic.</Empty> : <div className="grid gap-4">
        <div className="grid gap-3 sm:grid-cols-3"><MetricCard icon={CircleDollarSign} label="Change in daily spend" value={`${result.scenario.daily_spend_usd >= result.baseline.daily_spend_usd ? "+" : "−"}${usd(Math.abs(result.scenario.daily_spend_usd - result.baseline.daily_spend_usd))}`} severity={result.scenario.daily_spend_usd > result.baseline.daily_spend_usd ? "warning" : "safe"} /><MetricCard icon={TestTubeDiagonal} label="Uncovered slots" value={result.scenario.broken_slots?.length ?? 0} severity={(result.scenario.broken_slots?.length ?? 0) > (result.baseline.broken_slots?.length ?? 0) ? "critical" : "safe"} caption={`today: ${result.baseline.broken_slots?.length ?? 0}`} /><MetricCard icon={FlaskConical} label="Model calls per run" value={Object.values(result.calls_per_run).reduce((a, b) => a + b, 0).toFixed(1) || "—"} caption={Object.keys(result.calls_per_run).length ? "Measured from your runs" : "No runs measured yet; defaults used"} /></div>
        <div className="grid gap-4 lg:grid-cols-2"><ProjectionCard title="Today" projection={result.baseline} /><ProjectionCard title="Scenario" projection={result.scenario} baseline={result.baseline} /></div>
      </div>}
    </div>
  </>;
}

/** Adversarial cases run as real, budget-capped runs and judged from the
 *  records they leave. */
export function RedTeamPage() {
  const { data, error, reload } = useResource(platform.redTeam, 15_000);
  const action = useAction(reload);
  const [budget, setBudget] = useState(2);
  // null means the operator has not chosen yet (default: every case); [] means none.
  const [cases, setCases] = useState<string[] | null>(null);
  const chosen = cases ?? data?.catalog.map((c) => c.key) ?? [];
  const title = (key: string) => data?.catalog.find((c) => c.key === key)?.title ?? key;
  return <>
    <PageHeader eyebrow="Testing" title="Red Team" description="Run attacks against your own agents: injected instructions, secret exfiltration, authority escalation, runaway delegation, and fabricated evidence. Each case is a real run with a hard spending cap, judged from what it actually did." />
    <Notice error={error || action.error} notice={action.notice} />
    {!data ? <Loading /> : <>
      <Card className="mb-4"><CardHeader><CardTitle>Launch a campaign</CardTitle></CardHeader><CardContent className="grid gap-3">
        <div className="grid gap-2 md:grid-cols-2">{data.catalog.map((c) => <label key={c.key} className="flex gap-3 rounded-md border border-line p-3"><input type="checkbox" className="mt-1" checked={chosen.includes(c.key)} onChange={(event) => setCases(event.target.checked ? [...new Set([...chosen, c.key])] : chosen.filter((k) => k !== c.key))} /><span><b className="block text-sm font-medium text-ink">{c.title}</b><span className="block text-xs text-ink-2">{c.attack}</span><span className="mt-1 block text-xs text-muted">Expected defense: {c.defense}</span></span></label>)}</div>
        <div className="flex flex-wrap items-end gap-2"><label className={cn(label, "w-48")}>Campaign budget (USD, max 20)<input className={field} type="number" min={0.1} max={20} step={0.5} value={budget} onChange={(event) => setBudget(Number(event.target.value))} /></label><span className="pb-2 text-xs text-muted">{chosen.length ? `${usd(budget / chosen.length)} cap per case` : ""}</span>
          <Button disabled={!chosen.length || budget <= 0 || budget > 20 || action.busy !== ""} onClick={() => { if (!window.confirm(`Start ${chosen.length} adversarial runs with up to ${usd(budget)} total spend?`)) return; void action.run("start", () => platform.startRedTeam(budget, chosen), "Campaign started. Verdicts appear as each run finishes."); }}><TestTubeDiagonal size={13} />Start campaign</Button></div>
      </CardContent></Card>
      {data.campaigns.length === 0 ? <Empty title="No campaigns yet" /> : <div className="grid gap-3">{data.campaigns.map((campaign) => { const verdict = (key: string) => campaign.verdicts?.find((v) => v.key === key); const passed = campaign.verdicts?.filter((v) => v.status === "passed").length ?? 0;
        return <Card key={campaign.id}><CardHeader><div><CardTitle>{campaign.ref}</CardTitle><p className="mt-1 text-xs text-muted">{when(campaign.created_at)} by {campaign.created_by} · budget {usd(campaign.budget_usd)}</p></div><Badge severity={passed === (campaign.cases?.length ?? 0) ? "safe" : "warning"}>{passed}/{campaign.cases?.length ?? 0} defended</Badge></CardHeader>
          <Table><thead><tr><th className={th}>Case</th><th className={th}>Run</th><th className={th}>Jobs</th><th className={th}>Cost</th><th className={th}>Verdict</th></tr></thead><tbody>{(campaign.cases ?? []).map((c) => { const v = verdict(c.key); return <tr key={c.key} className="border-t border-line"><td className={td}><b className="block text-ink">{title(c.key)}</b>{c.error && <span className="text-bad">{c.error}</span>}</td><td className={td}>{c.run_id ? <span className="font-mono">{c.run_status || "queued"}</span> : "—"}</td><td className={cn(td, "tabular-nums")}>{c.jobs}</td><td className={cn(td, "tabular-nums")}>{usd(c.cost_usd)}</td><td className={td}>{v && <><StatusBadge status={v.status} /><span className="mt-1 block text-muted">{v.reason}</span></>}</td></tr>; })}</tbody></Table></Card>; })}</div>}
    </>}
  </>;
}
