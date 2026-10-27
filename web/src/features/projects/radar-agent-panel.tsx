"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Bot, RefreshCw, Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { agentBusy, analysisStatus, sourceFreshness, type RadarAgentState } from "./radar-agent";

const formatDate = (value: string) => new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(new Date(value)) + " UTC";
const statusURL = "/api/control-plane/project-apps/world-future-radar/refresh";

async function readAgent(init?: RequestInit): Promise<RadarAgentState> {
  const response = await fetch(statusURL, { cache: "no-store", ...init });
  const body = await response.json() as RadarAgentState & { error?: string };
  if (!response.ok) throw new Error(body.error ?? "Radar agent unavailable");
  return body;
}

/** Starts the World Future Radar agent: fetch the latest publisher news, then a Rori analysis mission. */
export function RadarAgentPanel({ onUpdated }: { onUpdated?: () => void }) {
  const [state, setState] = useState<RadarAgentState | null>(null);
  const [role, setRole] = useState("");
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try { setState(await readAgent()); setError(""); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Radar agent unavailable"); }
  }, []);
  useEffect(() => { fetch("/api/auth/me").then((r) => r.json()).then((user) => setRole(user.role ?? "")).catch(() => undefined); }, []);
  // Poll quickly while the search or the analysis is moving, slowly otherwise.
  const busy = agentBusy(state);
  useEffect(() => {
    const timer = window.setTimeout(() => void load(), state ? (busy ? 5_000 : 30_000) : 0);
    return () => window.clearTimeout(timer);
  }, [load, state, busy]);

  const start = async () => {
    setStarting(true); setError("");
    try { setState(await readAgent({ method: "POST" })); onUpdated?.(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "The radar agent could not start"); void load(); }
    finally { setStarting(false); }
  };

  const latest = state?.latest_refresh;
  const freshness = sourceFreshness(state);
  const analysis = analysisStatus(state);
  const canWrite = role === "admin" || role === "operator";
  const runID = latest?.status === "completed" ? latest.jarvis_run_id : null;
  return <section aria-label="World Future Radar agent" className="mt-4 grid gap-4 rounded-lg border border-accent-line bg-accent-soft p-4 lg:grid-cols-[1fr_auto] lg:items-center">
    <div className="flex items-start gap-3">
      <span className="grid size-10 shrink-0 place-items-center rounded-lg bg-accent-fill text-white"><Bot size={18} /></span>
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2"><h3 className="text-sm font-semibold text-ink">Latest news + analysis</h3>{state && <><Badge severity={freshness.severity}>{freshness.label}</Badge><Badge severity={analysis.severity}>{analysis.label}</Badge></>}</div>
        <p className="mt-1 max-w-2xl text-xs leading-5 text-ink-2">Searches the approved publisher feeds and saves the latest articles, then Rori reviews them in a mission: the five most decision-relevant developments, duplicates and weak sources. Your model routing and budget apply.</p>
        {state && <p className="mt-1 text-[10px] text-muted">{state.last_successful_check ? <>Last checked {formatDate(state.last_successful_check)} ({freshness.detail})</> : freshness.detail}{latest && <> · {latest.ref} · {latest.item_count} articles</>}</p>}
        {analysis.detail && <p className="mt-1 text-[10px] text-ink-2">{analysis.detail}</p>}
        {error && <p role="alert" className="mt-2 text-[11px] text-bad">{error}</p>}
      </div>
    </div>
    <div className="flex flex-wrap items-center gap-2 lg:justify-end">
      {runID && <Link href={`/missions?run=${runID}`}><Button variant="outline">{analysis.label === "Analysis ready" ? "Open analysis" : "Open mission"}</Button></Link>}
      {canWrite
        ? <Button onClick={() => void start()} disabled={starting || busy}>{starting ? <><RefreshCw size={13} className="animate-spin" />Searching feeds…</> : busy ? <><RefreshCw size={13} className="animate-spin" />{analysis.label}…</> : <><Sparkles size={13} />Get latest + analysis</>}</Button>
        : role && <p className="text-[10px] text-muted">Operators and admins can start the agent.</p>}
    </div>
  </section>;
}
