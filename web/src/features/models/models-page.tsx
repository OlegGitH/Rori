"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Activity, BrainCircuit, CalendarDays, CircleDollarSign, Gauge, Pencil, Plus, RefreshCw, ShieldAlert, Wallet } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { Progress } from "@/components/ui/progress";
import { ProviderAdvisorPanel } from "@/features/system/provider-advisor-panel";
import { APINexRoutingPanel } from "./apinex-routing-panel";
import { modelService } from "@/services/models";
import type { ModelMode, ModelOverview, ModelProfile } from "@/types/models";
import { budgetFromForm, formatProviderLimits, profileSummary, slotRows, statusSeverity, usage, usageTone, usd } from "./model-view";

const field = "h-9 w-full rounded-md border border-line-strong bg-surface px-3 text-sm text-ink outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30";

function useModelOverview() {
  const [overview, setOverview] = useState<ModelOverview | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try { setOverview(await modelService.overview()); setError(""); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load the model steward"); }
  }, []);
  useEffect(() => {
    let active = true;
    modelService.overview().then((value) => { if (active) setOverview(value); })
      .catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Could not load the model steward"); });
    const timer = window.setInterval(() => void load(), 30_000);
    return () => { active = false; window.clearInterval(timer); };
  }, [load]);
  return { overview, error, setError, load, setOverview };
}

function Notice({ error, notice }: { error: string; notice: string }) {
  if (error) return <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-3 py-2 text-sm text-bad">{error}</div>;
  if (notice) return <div role="status" className="mb-4 rounded-md border border-ok-line bg-ok-soft px-3 py-2 text-sm text-ok">{notice}</div>;
  return null;
}

function relative(iso: string | undefined) {
  if (!iso) return "";
  const hours = (new Date(iso).getTime() - Date.now()) / 3_600_000;
  if (hours < 1) return "in under an hour";
  if (hours < 48) return `in ${Math.round(hours)} h`;
  return `in ${Math.round(hours / 24)} days`;
}

/** Registers a route the steward does not know yet, optionally with its price. */
function AddModelForm({ onAdd }: { onAdd: (reference: string, input?: number, output?: number) => Promise<void> }) {
  const [reference, setReference] = useState("");
  const [input, setInput] = useState("");
  const [output, setOutput] = useState("");
  return <form className="grid gap-2 sm:grid-cols-[1fr_7rem_7rem_auto] sm:items-end" onSubmit={(event) => { event.preventDefault(); const priced = input.trim() !== "" && output.trim() !== ""; void onAdd(reference.trim(), priced ? Number(input) : undefined, priced ? Number(output) : undefined).then(() => { setReference(""); setInput(""); setOutput(""); }); }}>
    <label className="grid gap-1 text-xs font-medium text-ink-2">Model route<input required className={field} placeholder="provider::model, e.g. openai::gpt-5.6-luna" value={reference} onChange={(event) => setReference(event.target.value)} /></label>
    <label className="grid gap-1 text-xs font-medium text-ink-2">Input $/1M<input className={field} inputMode="decimal" placeholder="optional" value={input} onChange={(event) => setInput(event.target.value)} /></label>
    <label className="grid gap-1 text-xs font-medium text-ink-2">Output $/1M<input className={field} inputMode="decimal" placeholder="optional" value={output} onChange={(event) => setOutput(event.target.value)} /></label>
    <Button type="submit" disabled={!reference.includes("::")}><Plus size={13} />Add model</Button>
  </form>;
}

function PriceEditor({ profile, onSave, onCancel }: { profile: ModelProfile; onSave: (input: number, output: number) => Promise<void>; onCancel: () => void }) {
  const [input, setInput] = useState(String(profile.input_usd_per_m ?? ""));
  const [output, setOutput] = useState(String(profile.output_usd_per_m ?? ""));
  return <form className="flex items-center gap-1" onSubmit={(event) => { event.preventDefault(); void onSave(Number(input), Number(output)); }}>
    <input aria-label="Input price per million tokens" className={`${field} h-8 w-20`} value={input} onChange={(event) => setInput(event.target.value)} />
    <input aria-label="Output price per million tokens" className={`${field} h-8 w-20`} value={output} onChange={(event) => setOutput(event.target.value)} />
    <Button type="submit" variant="secondary">Save</Button>
    <Button variant="ghost" onClick={onCancel}>Cancel</Button>
  </form>;
}

export function ModelsPage() {
  const { overview, error, setError, load } = useModelOverview();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [pricing, setPricing] = useState<string | null>(null);
  const policy = overview?.policies[0];
  const profiles = overview?.profiles ?? [];
  const rows = slotRows(policy);

  async function run(action: () => Promise<unknown>, message: string) {
    setBusy(true); setNotice(""); setError("");
    try { await action(); await modelService.refresh(); await load(); setNotice(message); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Model steward request failed"); }
    finally { setBusy(false); }
  }

  return <>
    <PageHeader eyebrow="AI & tools" title="Model Steward"
      description="Learns each model's health, quality per role and complexity, and cost from saved outcomes and critic scores, then publishes the routing policy new runs use. It spends no model tokens except tiny probes of failing models."
      actions={<Button disabled={busy} onClick={() => void run(async () => undefined, "Steward cycle completed; the policy reflects the latest outcomes.")}><RefreshCw size={13} />Run cycle now</Button>} />
    <APINexRoutingPanel onSaved={async()=>{await modelService.refresh();await load()}} />
    <ProviderAdvisorPanel />
    <Notice error={error} notice={notice} />
    <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <MetricCard label="Models tracked" value={profiles.length} icon={BrainCircuit} />
      <MetricCard label="Available" value={profiles.filter((p) => p.status === "available" || p.status === "unknown").length} icon={Activity} severity="safe" />
      <MetricCard label="Degraded or exhausted" value={profiles.filter((p) => p.status === "degraded" || p.status === "exhausted").length} icon={ShieldAlert} severity="warning" />
      <MetricCard label="Policy version" value={policy ? `v${policy.version}` : "None"} icon={Gauge} />
    </div>
    {overview && profiles.length > 0 && !profiles.some((p) => p.status === "available" || p.status === "unknown") && <div role="alert" className="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-bad-line bg-bad-soft px-4 py-3 text-sm text-ink-2"><ShieldAlert size={16} className="text-bad" /><span className="flex-1"><b className="text-ink">No model can run yet.</b> {profiles.every((p) => p.status === "unavailable") ? "None of these providers has a tested credential." : "Every known model is out of credits or failing."}</span><Link href="/settings/vault"><Button>Connect a provider</Button></Link></div>}
    <Card className="mb-4">
      <CardHeader><div><CardTitle>Routing policy</CardTitle><p className="mt-1 text-xs text-muted">Primary first, then fallbacks in order. Explore routes are tried on a small share of quick and standard runs so the steward keeps learning.{policy && ` Published ${new Date(policy.created_at).toLocaleString("en-US")}.`}</p></div></CardHeader>
      <CardContent className="overflow-x-auto">
        {rows.length === 0 ? <p className="text-sm text-muted">No policy yet. New runs use the configured models until the first steward cycle.</p> :
          <table className="w-full text-left text-xs"><thead className="text-[10px] uppercase tracking-wide text-muted"><tr><th className="py-2 pr-3">Role</th><th className="pr-3">Tier</th><th className="pr-3">Primary</th><th className="pr-3">Fallbacks</th><th>Exploring</th></tr></thead>
            <tbody>{rows.map((row) => <tr key={row.slot} className="border-t border-line"><td className="py-2 pr-3 font-medium capitalize">{row.role}</td><td className="pr-3 capitalize">{row.tier}</td><td className="pr-3 font-mono">{row.primary}</td><td className="pr-3 font-mono text-muted">{row.fallbacks.join(" → ") || "—"}</td><td className="font-mono text-muted">{row.explore.join(", ") || "—"}</td></tr>)}</tbody></table>}
      </CardContent>
    </Card>
    <Card>
      <CardHeader><div><CardTitle>Models</CardTitle><p className="mt-1 text-xs text-muted">Quality is 0-10, learned from critic scores and success rates; cost is per call at the recorded price. Preferred models lead wherever they are eligible; disabled models are never routed.</p></div></CardHeader>
      <CardContent className="overflow-x-auto">
        <table className="w-full text-left text-xs"><thead className="text-[10px] uppercase tracking-wide text-muted"><tr><th className="py-2 pr-3">Model</th><th className="pr-3">Status</th><th className="pr-3">Price in / out per 1M</th><th className="pr-3">Best quality</th><th className="pr-3">Primary for</th><th>Mode</th></tr></thead>
          <tbody>{profiles.map((profile) => {
            const summary = profileSummary(profile, policy);
            return <tr key={profile.reference} className="border-t border-line align-top">
              <td className="py-2 pr-3"><div className="font-mono font-medium">{profile.reference}</div><div className="text-[10px] text-muted">{profile.function_tools ? "Function tools" : "No function tools"}</div></td>
              <td className="pr-3"><Badge severity={statusSeverity(profile.status)}>{profile.status}</Badge>{profile.status_reason && <div className="mt-1 max-w-56 text-[10px] text-muted">{profile.status_reason}</div>}</td>
              <td className="pr-3">{pricing === profile.reference
                ? <PriceEditor profile={profile} onCancel={() => setPricing(null)} onSave={(input, output) => run(async () => { await modelService.update({ reference: profile.reference, input_usd_per_m: input, output_usd_per_m: output }); setPricing(null); }, `Price for ${profile.reference} recorded.`)} />
                : <div className="flex items-start gap-2"><span>{profile.price_source === "unknown" ? <span className="text-warn">Unpriced</span> : <>{usd(profile.input_usd_per_m)} / {usd(profile.output_usd_per_m)}</>}<span className="block text-[10px] text-muted">{profile.price_source === "unknown" ? "Budgeted at $15 / $75 until set" : profile.price_source === "operator" ? "Your price" : "List price"}</span></span><button aria-label={`Edit price of ${profile.reference}`} title="Edit price" className="rounded p-1 text-muted hover:bg-hover hover:text-ink" onClick={() => setPricing(profile.reference)}><Pencil size={12} /></button></div>}</td>
              <td className="pr-3">{summary.bestQuality === null ? "—" : <><strong>{summary.bestQuality.toFixed(1)}</strong><div className="text-[10px] text-muted">{summary.bestSlot} · {summary.scored} scored</div></>}</td>
              <td className="pr-3 text-ink-2">{summary.primaryIn.join(", ") || "—"}</td>
              <td><select aria-label={`Mode for ${profile.reference}`} className={`${field} h-8 w-28`} value={profile.mode} disabled={busy}
                onChange={(event) => void run(() => modelService.update({ reference: profile.reference, mode: event.target.value as ModelMode }), `${profile.reference} is now ${event.target.value}.`)}>
                <option value="auto">Auto</option><option value="preferred">Preferred</option><option value="disabled">Disabled</option></select></td>
            </tr>;
          })}</tbody></table>
        <div className="mt-5 border-t border-line pt-4"><h3 className="mb-2 text-xs font-semibold text-ink">Add a model the steward should consider</h3><AddModelForm onAdd={(reference, input, output) => run(() => modelService.update(input === undefined ? { reference, mode: "auto" } : { reference, input_usd_per_m: input, output_usd_per_m: output }), `${reference} added; it is considered from the next cycle.`)} /></div>
      </CardContent>
    </Card>
  </>;
}

export function CostsPage() {
  const { overview, error, setError, load } = useModelOverview();
  const [notice, setNotice] = useState("");
  const [form, setForm] = useState<{ run_usd: string; run_tokens: string; daily_usd: string; monthly_usd: string; providers: string; exploration: string } | null>(null);
  const budget = overview?.budget;
  const settings = budget?.settings;
  const editing = form ?? (settings ? {
    run_usd: settings.run_usd?.toString() ?? "", run_tokens: settings.run_tokens?.toString() ?? "", daily_usd: settings.daily_usd?.toString() ?? "",
    monthly_usd: settings.monthly_usd?.toString() ?? "", providers: formatProviderLimits(settings.provider_monthly_usd ?? {}), exploration: String(Math.round(settings.exploration_rate * 100)),
  } : null);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!editing) return;
    const parsed = budgetFromForm(editing);
    if (typeof parsed === "string") { setError(parsed); return; }
    try { await modelService.updateBudget(parsed); setForm(null); await load(); setNotice("Budget saved. New limits apply to the next model call."); setError(""); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save the budget"); }
  }

  const daily = usage(budget?.spent_today_usd ?? 0, settings?.daily_usd ?? null);
  const monthly = usage(budget?.spent_month_usd ?? 0, settings?.monthly_usd ?? null);
  const providers = [...new Set([...Object.keys(settings?.provider_monthly_usd ?? {}), ...Object.keys(budget?.provider_month_usd ?? {})])].sort();
  return <>
    <PageHeader eyebrow="Infrastructure" title="Costs & budgets"
      description="Every model call is estimated and admitted against the run, daily, monthly, and provider limits before it is sent. Over a limit, a step moves to a cheaper model; when none fits it pauses until the limit resets or you raise it." />
    <ProviderAdvisorPanel initialStep="usage" />
    <Notice error={error} notice={notice} />
    <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <MetricCard label="Spent today" value={usd(budget?.spent_today_usd ?? 0)} caption={settings?.daily_usd ? `of ${usd(settings.daily_usd)}` : "no daily limit"} icon={Wallet} severity={daily !== null && daily >= 80 ? "warning" : "info"} />
      <MetricCard label="Spent this month" value={usd(budget?.spent_month_usd ?? 0)} caption={settings?.monthly_usd ? `of ${usd(settings.monthly_usd)}` : "no monthly limit"} icon={CalendarDays} severity={monthly !== null && monthly >= 80 ? "warning" : "info"} />
      <MetricCard label="Per-run limit" value={usd(settings?.run_usd)} caption={settings?.run_tokens ? `${settings.run_tokens.toLocaleString("en-US")} tokens` : "no token limit"} icon={CircleDollarSign} />
      <MetricCard label="Exploration" value={`${Math.round((settings?.exploration_rate ?? 0) * 100)}%`} caption="of quick and standard runs" icon={Gauge} />
    </div>
    <div className="grid gap-4 xl:grid-cols-[1.2fr_1fr]">
      <Card>
        <CardHeader><CardTitle>Spend against limits</CardTitle></CardHeader>
        <CardContent className="space-y-4 text-xs">
          {[{ label: "Today", percent: daily, spent: budget?.spent_today_usd ?? 0, limit: settings?.daily_usd ?? null, reset: budget?.day_resets_at },
            { label: "This month", percent: monthly, spent: budget?.spent_month_usd ?? 0, limit: settings?.monthly_usd ?? null, reset: budget?.month_resets_at },
            ...providers.map((name) => ({ label: `${name} (month)`, percent: usage(budget?.provider_month_usd[name] ?? 0, settings?.provider_monthly_usd[name] ?? null), spent: budget?.provider_month_usd[name] ?? 0, limit: settings?.provider_monthly_usd[name] ?? null, reset: budget?.month_resets_at })),
          ].map((row) => <div key={row.label}>
            <div className="mb-1 flex justify-between"><span className="font-medium">{row.label}</span><span className="text-muted">{usd(row.spent)} / {usd(row.limit)}{row.percent !== null && ` · ${row.percent}%`}</span></div>
            <Progress value={row.percent ?? 0} tone={usageTone(row.percent)} />
            {row.reset && row.limit !== null && <div className="mt-1 text-[11px] text-muted" title={new Date(row.reset).toLocaleString("en-US")}>Resets {relative(row.reset)}</div>}
          </div>)}
          <p className="text-[11px] text-muted">Spend counts recorded call costs plus reservations for calls in flight. Unpriced models are budgeted at a conservative $15 / $75 per million tokens until you record their price on the Models page.</p>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Limits</CardTitle></CardHeader>
        <CardContent>{editing && <form className="grid gap-3 text-xs" onSubmit={save}>
          {([["run_usd", "Per run (USD)"], ["run_tokens", "Per run (tokens)"], ["daily_usd", "Daily (USD)"], ["monthly_usd", "Monthly (USD)"]] as const).map(([key, label]) =>
            <label key={key} className="grid gap-1"><span className="font-medium">{label}</span><input className={field} inputMode="decimal" placeholder="Unlimited" value={editing[key]} onChange={(event) => setForm({ ...editing, [key]: event.target.value })} /></label>)}
          <label className="grid gap-1"><span className="font-medium">Monthly per provider (provider=USD per line)</span><textarea className={`${field} h-20 py-2 font-mono`} placeholder="anthropic=50" value={editing.providers} onChange={(event) => setForm({ ...editing, providers: event.target.value })} /></label>
          <label className="grid gap-1"><span className="font-medium">Exploration (% of runs, 0-50)</span><input className={field} inputMode="numeric" value={editing.exploration} onChange={(event) => setForm({ ...editing, exploration: event.target.value })} /></label>
          <div className="flex gap-2"><Button type="submit">Save limits</Button>{form && <Button type="button" variant="secondary" onClick={() => setForm(null)}>Discard</Button>}</div>
        </form>}</CardContent>
      </Card>
    </div>
  </>;
}
