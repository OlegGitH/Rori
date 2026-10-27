"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { ArrowUpRight, BrainCircuit, CalendarClock, Database, FileText, FolderKanban, Globe2, Radar, RefreshCw, Target } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { RadarAgentPanel } from "./radar-agent-panel";

type ProjectApplication = {
  id: string;
  name: string;
  status: "online" | "unreachable";
  version: string;
  public_url: string;
  report_url: string;
  dataset: string;
  generated_at: string;
  last_analysis: string;
  next_analysis: string | null;
  counts: { domains: number; active_events: number; active_forecasts: number; new_signals: number };
  latest_report: { ref: string; title: string; week_ending: string; executive_summary: string };
};
type FlyBrainApplication = {
  id: string; name: string; status: "online" | "unreachable"; version: string; public_url: string; project_url: string;
  description: string; generated_at: string; counts: { ideas: number; active_experiments: number|null; roadmap_phases: number; high_impact: number };
};

const formatDate = (value: string) => new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(new Date(value)) + " UTC";

export function ProjectApplications() {
  const [application, setApplication] = useState<ProjectApplication | null>(null);
  const [flyBrain, setFlyBrain] = useState<FlyBrainApplication | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [radarResult, flyResult] = await Promise.allSettled([
        fetch("/api/control-plane/project-apps/world-future-radar", { cache: "no-store" }).then(async (response) => { const body = await response.json() as ProjectApplication & { error?: string }; if (!response.ok) throw new Error(body.error ?? "World Future Radar unavailable"); return body; }),
        fetch("/api/control-plane/project-apps/fly-brain", { cache: "no-store" }).then(async (response) => { const body = await response.json() as FlyBrainApplication & { error?: string }; if (!response.ok) throw new Error(body.error ?? "Fly-Brain NeuroAI unavailable"); return body; }),
      ]);
      if (radarResult.status === "fulfilled") setApplication(radarResult.value);
      if (flyResult.status === "fulfilled") setFlyBrain(flyResult.value);
      if (radarResult.status === "rejected" && flyResult.status === "rejected") throw radarResult.reason;
      setError(radarResult.status === "rejected" || flyResult.status === "rejected" ? "One project application did not answer the latest health check." : "");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Project application unavailable");
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    const frame = requestAnimationFrame(() => void load());
    const timer = window.setInterval(() => void load(), 15_000);
    return () => { cancelAnimationFrame(frame); window.clearInterval(timer); };
  }, [load]);

  return <Card className="mt-4">
    <CardHeader>
      <div><CardTitle>Project applications</CardTitle><p className="mt-1 text-xs text-muted">Independent products built and monitored through Rori.</p></div>
      <div className="flex gap-2"><Link href="/project-overview"><Button variant="outline" className="h-8"><FolderKanban size={13} />Project overview</Button></Link><Button variant="outline" className="h-8" onClick={() => void load()} disabled={loading}><RefreshCw size={13} className={loading ? "animate-spin" : ""} />Refresh</Button></div>
    </CardHeader>
    <CardContent>
      {error && !application && !flyBrain && <div role="alert" className="rounded-md border border-bad-line bg-bad-soft p-4 text-xs text-bad">{error}</div>}
      {loading && !application && !flyBrain && <div className="grid min-h-32 place-items-center text-xs text-muted">Loading application status…</div>}
      {flyBrain && <section className="mb-4 grid gap-4 rounded-lg border border-ok-line bg-ok-soft p-4 xl:grid-cols-[1.2fr_1fr_auto] xl:items-center"><div className="flex items-start gap-3"><span className="grid size-10 shrink-0 place-items-center rounded-lg bg-info-soft text-info"><BrainCircuit size={20} /></span><div><div className="flex items-center gap-2"><h3 className="font-semibold text-ink">{flyBrain.name}</h3><Badge severity={flyBrain.status === "online" ? "safe" : "critical"}>{flyBrain.status}</Badge></div><p className="mt-1 text-[10px] text-muted">Independent research web app · v{flyBrain.version}</p><p className="mt-2 max-w-xl text-xs leading-5 text-ink-2">{flyBrain.description}</p></div></div><div className="grid grid-cols-4 gap-2"><MiniStat value={flyBrain.counts.ideas} label="Ideas" /><MiniStat value={flyBrain.counts.active_experiments} label="Active" /><MiniStat value={flyBrain.counts.roadmap_phases} label="Phases" /><MiniStat value={flyBrain.counts.high_impact} label="High impact" /></div><div className="flex gap-2"><a href={flyBrain.public_url} target="_blank" rel="noreferrer" className="inline-flex h-9 items-center gap-2 rounded-md bg-info-soft px-3 text-xs font-semibold text-ink hover:bg-ok-line">Open map <ArrowUpRight size={13} /></a><Link href={flyBrain.project_url}><Button variant="outline">Project</Button></Link></div></section>}
      {application && <><div className="grid gap-4 xl:grid-cols-[1.1fr_1.4fr_.8fr]">
        <section className="rounded-lg border border-line bg-surface-2 p-4">
          <div className="flex items-start gap-3"><span className="grid size-10 place-items-center rounded-lg bg-accent-fill text-white"><Radar size={20} /></span><div><div className="flex items-center gap-2"><h3 className="font-semibold text-ink">{application.name}</h3><Badge severity={application.status === "online" ? "safe" : "critical"}>{application.status}</Badge></div><p className="mt-1 text-[10px] text-muted">Independent web app · v{application.version}</p></div></div>
          <p className="mt-4 text-xs leading-5 text-ink-2">Evidence-linked monitoring and explicit forecasts across technology, security, markets, energy, climate, health, defence, and space.</p>
          <div className="mt-4 flex flex-wrap gap-2"><a href={application.public_url} target="_blank" rel="noreferrer" className="inline-flex h-9 items-center gap-2 rounded-md bg-accent-fill px-3 text-xs font-semibold text-white hover:bg-accent-fill-hover">Open application <ArrowUpRight size={13} /></a><a href={application.report_url} target="_blank" rel="noreferrer" className="inline-flex h-9 items-center gap-2 rounded-md border border-line-strong bg-surface px-3 text-xs font-semibold text-ink-2 hover:bg-surface-2">Latest report <FileText size={13} /></a></div>
        </section>
        <section className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Stat icon={Globe2} label="Domains" value={application.counts.domains} />
          <Stat icon={Database} label="Events" value={application.counts.active_events} />
          <Stat icon={Target} label="Forecasts" value={application.counts.active_forecasts} />
          <Stat icon={Radar} label="New signals" value={application.counts.new_signals} />
        </section>
        <section className="rounded-lg border p-4">
          <div className="flex items-center gap-2"><CalendarClock size={15} className="text-accent-text" /><b className="text-xs">{application.latest_report.ref}</b></div>
          <h3 className="mt-2 text-xs font-semibold">{application.latest_report.title}</h3>
          <p className="mt-2 line-clamp-3 text-[10px] leading-4 text-muted">{application.latest_report.executive_summary}</p>
          <div className="mt-3 border-t pt-3 text-[9px] text-muted"><p>Last analysis: {formatDate(application.last_analysis)}</p><p className="mt-1">Dataset: {application.dataset.replaceAll("_", " ")}</p></div>
        </section>
      </div>
      <RadarAgentPanel onUpdated={() => void load()} /></>}
      {error && (application || flyBrain) && <p className="mt-3 text-[10px] text-warn">Showing available project snapshots. {error}</p>}
    </CardContent>
  </Card>;
}

function MiniStat({ value, label }: { value: number|null; label: string }) { return <div className="rounded-md border border-ok-line bg-surface p-2 text-center"><b className="block text-lg text-ink">{value??"—"}</b><span className="text-[8px] font-bold uppercase tracking-wide text-faint">{label}</span></div>; }

function Stat({ icon: Icon, label, value }: { icon: typeof Globe2; label: string; value: number }) {
  return <div className="rounded-lg border bg-surface p-3"><Icon size={15} className="text-accent-text" /><b className="mt-3 block text-2xl text-ink">{value}</b><span className="text-[9px] font-bold uppercase tracking-wide text-faint">{label}</span></div>;
}
