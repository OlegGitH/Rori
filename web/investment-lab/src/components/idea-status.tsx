"use client";
import { useEffect, useId, useRef, useState } from "react";
import { Bot, ChevronDown, Clock3, Radio, TrendingUp, X } from "lucide-react";
import type { InvestmentIdea, IdeaService } from "@lab/types/investment";
import { HTTPIdeaService } from "@lab/services/ideas";
import { assessedScore, confidenceTrend, dataLabel, statusDate } from "@lab/lib/tracking";
const defaultService = new HTTPIdeaService();
export function IdeaStatus({ idea, service = defaultService }: { idea: InvestmentIdea; service?: IdeaService }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [tracking, setTracking] = useState(idea.tracking);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const pinned = useRef(false);
  const checked = useRef(0);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open || Date.now() - checked.current < 30000) return;
    let active = true;
    setLoading(true);
    void service.status(idea.id).then((value) => {
      if (active) { setTracking(value); setError(""); checked.current = Date.now(); }
    }).catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Status unavailable"); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [open, idea.id, service]);
  useEffect(() => {
    if (!open) return;
    const outside = (event: PointerEvent) => { if (!root.current?.contains(event.target as Node)) { pinned.current = false; setOpen(false); } };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);
  const label = error ? "Status unavailable" : dataLabel(tracking);
  const close = () => { pinned.current = false; setOpen(false); };
  const model = tracking?.model ?? (tracking?.model_state === "not_run" ? "Not run" : "Unknown");
  const probability = assessedScore(tracking?.upside_probability, tracking?.confidence_method);
  const rows = [
    ["Market data", dataLabel(tracking)], ["Data provider", tracking?.data_provider ?? "None connected"],
    ["Model", model], ["Model status", tracking?.model_state === "not_run" ? "Analysis not run" : tracking?.model_state ?? "Unknown"],
    ["Last successful sync", statusDate(tracking?.last_synced_at, "Never synced")],
    ["Last analysis", statusDate(tracking?.last_analysis_at, "Not run")],
    ["Price-rise probability", probability], ["Probability change", confidenceTrend(tracking)],
    ["Analysis confidence", assessedScore(tracking?.analysis_confidence, tracking?.confidence_method)],
    ["Assessment method", tracking?.confidence_method ?? "Not evaluated"],
    ["Time horizon", tracking?.horizon ?? idea.content.horizon],
    ["Status checked", statusDate(tracking?.status_checked_at, "Not checked")],
  ];
  return <div ref={root} className="idea-monitor" onPointerEnter={(event) => { if (event.pointerType === "mouse") setOpen(true); }}
    onPointerLeave={() => { if (!pinned.current && !root.current?.contains(document.activeElement)) setOpen(false); }}
    onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) close(); }}
    onKeyDown={(event) => { if (event.key === "Escape") { event.stopPropagation(); close(); button.current?.focus(); } }}>
    <button ref={button} className="monitor-button" aria-label={`Status for ${idea.title}`} aria-expanded={open} aria-controls={id}
      onFocus={(event) => { if (event.currentTarget.matches(":focus-visible")) setOpen(true); }}
      onClick={() => { pinned.current = !pinned.current; setOpen(pinned.current); }}>
      <span className={`monitor-connection ${label === "Connected" ? "connected" : ""}`}><Radio size={13} />{label}</span>
      <span className="monitor-model"><Bot size={13} />{model}</span><ChevronDown size={13} />
    </button>
    <div className="monitor-outlook"><TrendingUp size={13} />Price-rise probability <strong>{probability}</strong><Clock3 size={12} /><span>{tracking?.last_synced_at ? "Sync details" : "Never synced"}</span></div>
    {open && <section id={id} role="region" aria-label={`Monitoring details for ${idea.title}`} className="monitor-popover">
      <header><div><strong>Card monitoring</strong><small>{idea.ref} · read-only status</small></div><button aria-label="Close monitoring details" onClick={close}><X size={15} /></button></header>
      <p className={`monitor-api ${error ? "failed" : ""}`} role="status">{loading ? "Checking Rori…" : error || "Status read from Rori"}</p>
      <dl>{rows.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
      <p className="monitor-explanation">{tracking?.reason ?? "No status record available."}</p>
      <p className="monitor-explanation">Analysis confidence measures evidence quality. Price-rise probability is a separate assessment, not a guarantee. Status checks do not fetch quotes or run a model.</p>
    </section>}
  </div>;
}
