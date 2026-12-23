"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Coins, KeyRound, RefreshCw, Wallet } from "lucide-react";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { AlienAgentDot } from "@/features/alien-agents/alien-agent-dot";
import type { AlienInventory } from "@/features/alien-agents/use-alien-inventory";
import { usage, usageTone, usd } from "@/features/models/model-view";
import { usageWidgetService, type UsageWidgetService } from "@/services/usage-widget";
import { formatTokens } from "./dashboard-view-model";
import { budgetWindows, providerRows, scopedWorkers, usagePreferenceKey, workerUsage } from "./usage-widget-model";
import { useUsagePreference, useUsageResource } from "./use-usage-widget";

type Props = { inventory: AlienInventory; projectID?: string; projectTitle?: string; service?: UsageWidgetService };

export function UsageBoardWidget(props: Props) {
  const identity = useConsoleIdentity();
  if (!identity) return null;
  const key = usagePreferenceKey(identity.id, identity.organization_id || identity.active_organization_id || "local");
  return <WidgetPreference key={key} preferenceKey={key} {...props} />;
}

function WidgetPreference({ preferenceKey, ...props }: Props & { preferenceKey: string }) {
  const preference = useUsagePreference(preferenceKey);
  return <section aria-labelledby="usage-widget-title" className="mt-4 overflow-hidden rounded-lg border border-line bg-surface" data-testid="usage-widget">
    <header className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-4">
      <div className="flex items-center gap-3"><span className="grid size-9 place-items-center rounded-md bg-accent-soft text-accent-text"><Coins size={18} /></span><div><h2 id="usage-widget-title" className="text-sm font-semibold text-ink">Tokens, budgets & Alien capacity</h2><p className="mt-1 text-xs text-muted">Usage and available capacity from saved records.</p></div></div>
      <label className="flex min-h-11 cursor-pointer items-center gap-2 text-xs font-semibold text-ink"><input type="checkbox" role="switch" aria-label="Show usage widget" checked={preference.enabled} onChange={event => preference.setEnabled(event.target.checked)} />Show widget</label>
    </header>
    {preference.storageError && <p role="alert" className="px-5 pt-3 text-xs text-warn">{preference.storageError}</p>}
    {preference.enabled ? <UsageContent {...props} /> : <p className="px-5 py-4 text-xs text-muted">Hidden in this browser for your user and organization. Widget polling is stopped. Agents and their permissions are unchanged.</p>}
  </section>;
}

function UsageContent({ inventory, projectID, projectTitle, service = usageWidgetService }: Props) {
  const advisor = useUsageResource(service.advisor);
  const workers = useUsageResource(service.workers);
  const data = advisor.data;
  const visibleWorkers = scopedWorkers(workers.data ?? [], inventory.agents, projectID);
  const tasks = inventory.tasks?.filter(task => !projectID || task.project_id === projectID);
  return <div className="space-y-4 p-4 sm:p-5" data-testid="usage-widget-content">
    <div className="flex flex-wrap items-center justify-between gap-3 text-xs"><p className="text-muted"><b className="text-ink">Organization API usage</b> · last 30 days · separate from signed-in Alien sessions</p><Button variant="outline" onClick={() => { advisor.refresh(); workers.refresh(); }}><RefreshCw size={13} />Refresh usage</Button></div>
    {advisor.error && <p role="alert" className="rounded-md bg-warn-soft p-3 text-xs text-warn">API usage: {advisor.error}</p>}
    {!data && <p role="status" className="text-xs text-muted">{advisor.error ? "API usage unavailable." : "Loading saved usage…"}</p>}
    {data && <>
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <UsageMetric label="Recorded API tokens" value={formatTokens(data.usage.totals.total_tokens)} detail={`${formatTokens(data.usage.totals.input_tokens)} input · ${formatTokens(data.usage.totals.output_tokens)} output`} />
        <UsageMetric label="Priced API cost" value={usd(data.usage.totals.priced_cost_usd, 4)} detail={`${usd(data.usage.totals.conservative_cost_usd, 4)} additional conservative estimate`} />
        {budgetWindows(data.budget).map(window => <div key={window.label} className="rounded-md border border-line bg-surface-2 p-3"><div className="flex items-center gap-1.5 text-xs text-muted"><Wallet size={13} />{window.label} budget remaining</div><b className="mt-1 block text-xl tabular-nums text-ink">{window.remaining == null ? "No limit set" : usd(window.remaining)}</b><p className="mt-1 text-[11px] text-muted">{usd(window.spent)} used / reserved{window.limit != null ? ` of ${usd(window.limit)}` : ""}</p>{window.limit != null && <Progress className="mt-2" value={usage(window.spent, window.limit) ?? 0} tone={usageTone(usage(window.spent, window.limit))} label={`${window.label} budget used`} />}<p className="mt-2 break-words text-[10px] text-muted">Resets {window.resets} (UTC)</p></div>)}
      </div>
      <details className="rounded-md border border-line"><summary className="cursor-pointer p-3 text-xs font-semibold text-ink"><KeyRound size={14} className="mr-2 inline" />Provider connections & usage · {data.connections.filter(item => item.configured).length} configured</summary><div className="overflow-x-auto"><table className="w-full min-w-[600px] text-left text-xs"><caption className="px-3 pb-3 text-left text-[11px] text-muted">Connection tests are dated observations. Configured credentials do not guarantee available credits.</caption><thead className="bg-surface-2 text-muted"><tr>{["Provider", "Connection", "Last credential test", "Tokens · 30 days", "Cost / estimate"].map(title => <th key={title} className="p-3 font-medium">{title}</th>)}</tr></thead><tbody>{providerRows(data).map(row => <tr key={row.provider} className="border-t border-line"><td className="p-3 font-semibold text-ink">{row.provider}</td><td className="p-3 text-ink-2">{row.state}</td><td className="p-3 text-muted">{row.connection?.last_tested_at ?? "Not tested"}</td><td className="p-3 tabular-nums">{row.usage ? formatTokens(row.usage.total_tokens) : "No recorded attempts"}</td><td className="p-3 tabular-nums">{row.usage ? `${usd(row.usage.priced_cost_usd, 4)} / ${usd(row.usage.conservative_cost_usd, 4)}` : "—"}</td></tr>)}</tbody></table></div></details>
      <p className="text-[11px] leading-5 text-muted">As of {data.usage.as_of}. {data.usage.totals.missing_usage_attempts} attempts lack complete usage. Cost is an estimate, not an invoice. Budgets include active reservations; provider usage lists saved attempts. Tests, external activity and fees may be missing.</p>
      <ProviderAllowance enabled={data.apinex.enabled} service={service} />
    </>}
    <section aria-label="Alien session capacity" className="rounded-md border border-line p-3 sm:p-4">
      <div className="flex flex-wrap items-center justify-between gap-3"><h3 className="flex items-center gap-2 text-sm font-semibold text-ink"><AlienAgentDot />Alien sessions {projectTitle ? `· ${projectTitle}` : "· all projects"}</h3><Link href="/alien-agents" className="text-xs font-semibold text-accent-text underline">Manage workers</Link></div>
      <p className="mt-2 text-xs leading-5 text-muted">Worker-lifetime observations, including other projects a shared worker can join. These tokens are separate from API usage and are not added to it. Subscription allowance remaining: <b>not reported</b>.</p>
      <p className="mt-2 text-xs text-ink-2">Saved task states: {tasks ? `${tasks.filter(task => task.status === "queued").length} queued · ${tasks.filter(task => task.status === "running").length} running · ${tasks.filter(task => task.status === "awaiting_review").length} awaiting review` : "loading"}{inventory.error ? " · task inventory unavailable or stale" : ""}</p>
      {workers.error && <p role="alert" className="mt-2 text-xs text-warn">Alien workers: {workers.error}</p>}
      {!workers.data && <p role="status" className="mt-3 text-xs text-muted">{workers.error ? "Worker capacity unavailable." : "Loading workers…"}</p>}
      {workers.data && visibleWorkers.length === 0 && <p className="mt-3 text-xs text-muted">No registered session workers in this scope. Manual Alien collaborators may still submit reports.</p>}
      {workers.data && visibleWorkers.length > 0 && <details className="mt-3"><summary className="cursor-pointer rounded-md bg-surface-2 p-3 text-xs font-semibold text-ink">View worker capacity · {visibleWorkers.length} workers · {visibleWorkers.filter(worker => !workerUsage(worker, Date.parse(workers.checked)).stale).length} recent heartbeats</summary><div className="mt-3 grid gap-3 lg:grid-cols-2">{visibleWorkers.map(worker => {
        const view = workerUsage(worker, Date.parse(workers.checked));
        return <article key={worker.id} aria-label={`${worker.runtime} capacity ${worker.name}`} className="min-w-0 rounded-md bg-surface-2 p-3"><div className="flex items-center gap-2"><AlienAgentDot interrupted={view.stale || worker.quota_blocked} /><b className="break-words text-xs text-ink">{worker.name}</b></div><p className="mt-1 break-words text-[11px] text-muted">{worker.runtime} · {worker.model || "Model unreported"}</p><p className={`mt-2 text-xs font-semibold ${view.stale || worker.quota_blocked || view.expired || view.tasksLeft === 0 ? "text-warn" : "text-ink-2"}`}>{view.state}</p><dl className="mt-3 grid grid-cols-2 gap-2 text-xs"><div><dt className="text-muted">Observed CLI tokens</dt><dd className="mt-1 font-semibold tabular-nums">{view.tokens == null ? "Not reported" : formatTokens(view.tokens)}</dd></div><div><dt className="text-muted">Task admissions left</dt><dd className="mt-1 font-semibold tabular-nums">{view.tasksLeft} of {worker.max_tasks}</dd></div></dl><p className="mt-2 break-words text-[10px] text-muted">Last heartbeat: {worker.last_seen}<br />Window ends: {worker.deadline_at ?? "Not started"}{worker.quota_blocked && <><br />Reported quota wait until: {worker.quota_until ?? "Not reported"}</>}</p></article>;
      })}</div></details>}
      {workers.checked && <p className="mt-3 text-[10px] text-muted">Worker records checked: {workers.checked}. Recent heartbeat is not proof of task completion.</p>}
    </section>
    <footer className="flex flex-wrap gap-x-4 gap-y-2 text-xs text-accent-text"><Link href="/costs" className="underline">Budget controls</Link><Link href="/settings/vault" className="underline">Provider vault & tests</Link><Link href="/docs/web-console#how-to-read-the-numbers" className="underline">How this widget works</Link><span className="text-muted">Refreshes every 30s while visible. Display only; hiding it never pauses work.</span></footer>
  </div>;
}

function UsageMetric({ label, value, detail }: { label: string; value: string; detail: string }) {
  return <div className="rounded-md border border-line bg-surface-2 p-3"><p className="text-xs text-muted">{label}</p><b className="mt-1 block text-xl tabular-nums text-ink">{value}</b><p className="mt-1 text-[11px] text-muted">{detail}</p></div>;
}

function ProviderAllowance({ enabled, service }: { enabled: boolean; service: UsageWidgetService }) {
  const [result, setResult] = useState<Awaited<ReturnType<UsageWidgetService["allowance"]>> | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => { controller.current?.abort(); }, []);
  async function check() {
    if (busy) return;
    const current = new AbortController(); controller.current = current;
    setBusy(true); setError("");
    try { const value = await service.allowance(AbortSignal.any([current.signal, AbortSignal.timeout(15_000)])); if (!current.signal.aborted) setResult(value); }
    catch { if (!current.signal.aborted) setError("Account allowance unavailable. Any displayed balance is the previous observation."); }
    finally { if (!current.signal.aborted) setBusy(false); }
  }
  return <div className="rounded-md border border-line bg-surface-2 p-3"><div className="flex flex-wrap items-center justify-between gap-3"><div><h3 className="text-xs font-semibold text-ink">Provider account allowance</h3><p className="mt-1 text-[11px] text-muted">Most account balances are not reported. APINex can report its own allowance when enabled; checking does not run a model.</p></div><Button variant="outline" disabled={!enabled || busy} onClick={() => void check()}>{busy ? "Checking…" : "Check APINex allowance"}</Button></div>{!enabled && <p className="mt-2 text-[11px] text-muted">APINex is disabled. Enable it separately in the Provider Vault.</p>}{error && <p role="alert" className="mt-2 text-xs text-warn">{error}</p>}{enabled && result && <><dl className="mt-3 grid gap-3 sm:grid-cols-3">{[["Wallet", result.data.wallet_usd == null ? "Not reported" : usd(result.data.wallet_usd)], ["Free tokens left", result.data.free_tokens_remaining == null ? "Not reported" : formatTokens(result.data.free_tokens_remaining)], ["Subscription tokens left", result.data.subscription_tokens_remaining == null ? "Not reported" : formatTokens(result.data.subscription_tokens_remaining)]].map(([title, value]) => <div key={title}><dt className="text-xs text-muted">{title}</dt><dd className="mt-1 text-sm font-semibold tabular-nums">{value}</dd></div>)}</dl><p className="mt-2 text-[10px] text-muted">Account observation: {result.fetched_at}. Provider-owned figures; no shared pool or cross-provider token conversion.</p></>}</div>;
}
