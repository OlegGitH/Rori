"use client";

import Link from "next/link";
import { AlertOctagon, ArrowRight, CheckCircle2, CircleDot, Info, RefreshCw, TriangleAlert } from "lucide-react";
import { Card } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import type { CheckStatus, Readiness } from "@/types/readiness";

const order: Record<CheckStatus, number> = { blocked: 0, attention: 1, info: 2, ok: 3 };
const icons = { blocked: AlertOctagon, attention: TriangleAlert, info: Info, ok: CheckCircle2 } as const;
const tones: Record<CheckStatus, string> = { blocked: "text-bad", attention: "text-warn", info: "text-info", ok: "text-ok" };
const labels: Record<CheckStatus, string> = { blocked: "Blocked", attention: "Needs you", info: "Optional", ok: "OK" };

/** What stops work, what waits on the operator, and what is fine, in that
 *  order. Every problem carries the action that resolves it. */
export function ReadinessPanel({ readiness, error, onRefresh }: { readiness: Readiness | null; error?: string | null; onRefresh: () => void }) {
  if (!readiness) {
    if (error) return <Card id="readiness" className="flex flex-wrap items-center gap-3 border-warn-line p-5"><TriangleAlert size={16} className="text-warn" /><div className="min-w-0 flex-1"><h2 className="text-sm font-semibold text-ink">Readiness unavailable</h2><p role="alert" className="mt-1 break-words text-xs text-warn">{error}</p></div><button onClick={onRefresh} className="rounded-md border border-line px-3 py-1.5 text-xs font-semibold text-ink-2 hover:bg-hover">Check again</button></Card>;
    return <Card id="readiness" className="flex items-center gap-3 p-5 text-sm text-muted"><CircleDot size={16} className="animate-pulse text-info" />Checking whether Rori can run work…</Card>;
  }
  const checks = [...readiness.checks].sort((a, b) => order[a.status] - order[b.status]);
  const blocked = checks.filter((check) => check.status === "blocked").length;
  const attention = checks.filter((check) => check.status === "attention").length;
  const headline = blocked ? `Setup blocked · ${blocked} item${blocked === 1 ? " stops" : "s stop"} work` : attention ? `${attention} item${attention === 1 ? " needs" : "s need"} attention` : "Readiness checks passed";
  const Headline = blocked ? AlertOctagon : attention ? TriangleAlert : CheckCircle2;
  return <Card id="readiness" className={cn("scroll-mt-20 overflow-hidden", error ? "border-warn-line" : blocked ? "border-bad-line" : attention ? "border-warn-line" : "border-ok-line")}>
    {error && <div role="alert" className="border-b border-warn-line bg-warn-soft px-5 py-3 text-xs text-warn">Check failed: {error}. Showing the last successful check.</div>}
    <div className="flex flex-wrap items-center gap-3 border-b border-line px-5 py-4">
      <Headline size={20} className={blocked ? "text-bad" : attention ? "text-warn" : "text-ok"} />
      <div className="min-w-0 flex-1"><h2 className="text-base font-semibold text-ink">{headline}</h2><p className="text-xs text-muted">Checked {new Date(readiness.generated_at).toLocaleTimeString()} from saved records and current service observations.</p></div>
      <button onClick={onRefresh} className="inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-semibold text-ink-2 hover:bg-hover"><RefreshCw size={13} />Check again</button>
    </div>
    <ul className="divide-y divide-line">{checks.map((check) => {
      const Icon = icons[check.status];
      const problem = check.status === "blocked" || check.status === "attention";
      return <li key={check.key} className={cn("flex flex-col gap-2 px-5 sm:flex-row sm:items-center sm:gap-4", problem ? "py-3.5" : "py-2.5")}>
        <span className={cn("flex w-44 shrink-0 items-center gap-2 text-sm font-semibold", problem ? "text-ink" : "text-ink-2")}><Icon size={15} className={tones[check.status]} aria-hidden />{check.label}<span className="sr-only">: {labels[check.status]}</span></span>
        <span className={cn("min-w-0 flex-1 text-sm", problem ? "text-ink-2" : "text-muted")}>{check.detail}</span>
        {check.action && (problem || check.status === "info") && <Link href={check.action} className={cn("inline-flex shrink-0 items-center gap-1.5 rounded-md border px-3 py-1.5 text-xs font-semibold", check.status === "blocked" ? "border-accent-fill bg-accent-fill text-white hover:bg-accent-fill-hover" : "border-line-strong text-ink-2 hover:bg-hover hover:text-ink")}>{check.action_label}<ArrowRight size={13} /></Link>}
      </li>;
    })}</ul>
  </Card>;
}
