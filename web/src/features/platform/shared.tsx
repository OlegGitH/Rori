"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Inbox, Loader2, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { Severity } from "@/types/control-plane";

export const field = "h-9 w-full rounded-md border border-line-strong bg-surface px-3 text-sm text-ink outline-none transition placeholder:text-faint focus:border-accent focus:ring-2 focus:ring-accent/30 disabled:opacity-60";
export const textArea = "min-h-24 w-full rounded-md border border-line-strong bg-surface px-3 py-2 text-sm text-ink outline-none transition placeholder:text-faint focus:border-accent focus:ring-2 focus:ring-accent/30";
export const label = "grid gap-1 text-xs font-medium text-ink-2";
export const th = "px-3 py-2 text-left text-[10px] font-bold uppercase tracking-wide text-muted";
export const td = "px-3 py-2.5 align-top text-xs text-ink-2";

/** Loads one resource, refreshes it on an interval, and keeps the last good
 *  value while a refresh fails. */
export function useResource<T>(load: () => Promise<T>, intervalMs = 30_000) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState("");
  const active = useRef(false);
  const sequence = useRef(0);
  const reload = useCallback(async () => {
    const request = ++sequence.current;
    try {
      const value = await load();
      if (active.current && request === sequence.current) { setData(value); setError(""); }
    } catch (cause) {
      if (active.current && request === sequence.current) setError(message(cause));
    }
  }, [load]);
  useEffect(() => {
    active.current = true;
    const initial = window.setTimeout(() => void reload(), 0);
    const timer = intervalMs > 0 ? window.setInterval(() => void reload(), intervalMs) : 0;
    return () => { active.current = false; sequence.current += 1; window.clearTimeout(initial); if (timer) window.clearInterval(timer); };
  }, [reload, intervalMs]);
  return { data, error, reload, setData };
}

/** Runs one mutation at a time and reports its outcome. */
export function useAction(after?: () => Promise<void> | void) {
  const inFlight = useRef(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const run = useCallback(async (key: string, action: () => Promise<unknown>, success = "") => {
    if (inFlight.current) return false;
    inFlight.current = true;
    setBusy(key); setError(""); setNotice("");
    try { await action(); if (success) setNotice(success); await after?.(); return true; }
    catch (cause) { setError(message(cause)); return false; }
    finally { inFlight.current = false; setBusy(""); }
  }, [after]);
  return { busy, error, notice, run, setError, setNotice };
}

export function message(cause: unknown) { return cause instanceof Error ? cause.message : "Request failed"; }

/** The signed-in role. Only a 401 means the session is missing; a rate limit or outage
 *  must not tell a signed-in operator to sign in. */
export async function loadSignedInRole(signedOut: string): Promise<string> {
  const response = await fetch("/api/auth/me", { cache: "no-store" });
  if (response.status === 401) throw new Error(signedOut);
  if (response.status === 429) throw new Error("Too many requests: your access could not be confirmed. Wait a moment, then refresh.");
  if (!response.ok) throw new Error(`Could not confirm your access (HTTP ${response.status}). Refresh to try again.`);
  return (await response.json()).role as string;
}

export function Notice({ error, notice }: { error?: string; notice?: string }) {
  if (error) return <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-3 py-2 text-sm text-bad">{error}</div>;
  if (notice) return <div role="status" className="mb-4 rounded-md border border-ok-line bg-ok-soft px-3 py-2 text-sm text-ok">{notice}</div>;
  return null;
}

export function Loading({ label: text = "Loading" }: { label?: string }) {
  return <div role="status" className="flex items-center gap-2 py-10 text-sm text-muted"><Loader2 size={15} className="animate-spin" />{text}…</div>;
}

export function Empty({ title, children }: { title: string; children?: React.ReactNode }) {
  return <div className="grid place-items-center gap-2 rounded-lg border border-dashed border-line-strong px-6 py-10 text-center"><Inbox size={20} className="text-faint" /><b className="text-sm font-semibold text-ink">{title}</b>{children && <div className="max-w-md text-xs text-muted">{children}</div>}</div>;
}

export function RefreshButton({ onClick, busy }: { onClick: () => void; busy?: boolean }) {
  return <Button variant="outline" onClick={onClick} disabled={busy}><RefreshCw size={13} className={busy ? "animate-spin" : ""} />Refresh</Button>;
}

export function Table({ children, className }: { children: React.ReactNode; className?: string }) {
  return <div className={cn("overflow-x-auto", className)}><table className="w-full min-w-[640px] border-collapse">{children}</table></div>;
}

export const severityTone: Record<string, Severity> = { low: "info", medium: "warning", high: "elevated", critical: "critical" };
export function SeverityBadge({ severity }: { severity: string }) { return <Badge severity={severityTone[severity] ?? "inactive"}>{severity}</Badge>; }

const statusTones: Record<string, Severity> = {
  awaiting_review: "warning", awaiting_resume: "warning", queued: "info", accepted: "safe",
  open: "warning", acknowledged: "info", investigating: "info", contained: "restricted", resolved: "safe", active: "critical", released: "safe", completed: "safe", aborted: "inactive",
  enabled: "safe", disabled: "inactive", approval: "warning", connected: "safe", not_configured: "inactive", error: "critical", healthy: "safe", degraded: "warning", down: "critical", unknown: "inactive",
  pass: "safe", warn: "warning", fail: "critical", passed: "safe", failed: "critical", pending: "info", inconclusive: "warning", running: "info", waiting: "warning", canceled: "inactive",
  allowed: "safe", approval_required: "warning", denied: "critical", limited: "info", pinned: "safe", drifted: "critical", new: "warning", removed: "inactive",
};
export function StatusBadge({ status, label: text }: { status: string; label?: string }) { return <Badge severity={statusTones[status] ?? "inactive"}>{text ?? status.replaceAll("_", " ")}</Badge>; }

export function when(iso: string | null | undefined) {
  if (!iso) return "—";
  const seconds = (Date.now() - new Date(iso).getTime()) / 1000;
  const future = seconds < 0;
  const value = Math.abs(seconds);
  const text = value < 60 ? `${Math.round(value)} s` : value < 3600 ? `${Math.round(value / 60)} min` : value < 172_800 ? `${Math.round(value / 3600)} h` : `${Math.round(value / 86_400)} days`;
  return future ? `in ${text}` : `${text} ago`;
}

export function usd(value: number) { return value < 0.01 && value > 0 ? `$${value.toFixed(4)}` : `$${value.toFixed(2)}`; }

export function Toggle({ checked, onChange, label: text, description, disabled }: { checked: boolean; onChange: (value: boolean) => void; label: string; description?: string; disabled?: boolean }) {
  return <label className={cn("flex cursor-pointer items-start justify-between gap-4 rounded-md border border-line px-3 py-2.5", disabled && "cursor-not-allowed opacity-60")}>
    <span><b className="block text-sm font-medium text-ink">{text}</b>{description && <span className="mt-0.5 block text-xs text-muted">{description}</span>}</span>
    <input type="checkbox" role="switch" className="mt-1 size-4 shrink-0" checked={checked} disabled={disabled} onChange={(event) => onChange(event.target.checked)} />
  </label>;
}
