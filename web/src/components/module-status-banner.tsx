"use client";

import Link from "next/link";
import { AlertTriangle, CircleDashed, Database, WifiOff } from "lucide-react";
import { moduleStatusForPath } from "@/config/module-status";
import { useControlPlane } from "@/hooks/use-control-plane";

/** The registry owns capability limits; the snapshot owns the data's origin. */
export function ModuleStatusBanner({ path }: { path: string }) {
  const { snapshot } = useControlPlane();
  const record = moduleStatusForPath(path);
  const historyCollections: Record<string, string> = { dashboard: "runs", portfolio: "projects", projects: "projects", "project-overview": "projects", "projects/[projectId]": "work_items", work: "work_items", missions: "runs", agents: "jobs", evidence: "evidence", decisions: "decisions", provenance: "evidence", epistemic: "evidence", activity: "events", audit: "events", devices: "devices", traces: "events", replay: "events" };
  const collection = historyCollections[record.path];
  const params = new URLSearchParams(collection ? { resource: collection } : {});
  if (record.path === "projects/[projectId]") params.set("project_id", path.split("/").filter(Boolean)[1]);
  const historyLink = <Link href={`/records?${params}`} prefetch={false} className="font-semibold text-accent-text underline">Browse complete saved history</Link>;
  const requiresBackend = record.status === "operational" || record.status === "derived";
  if (snapshot.source === "demo") return <div role="note" data-module-status="demonstration" className="mb-4 rounded-lg border border-warn-line bg-warn-soft px-3 py-2.5 text-xs text-warn"><b>Demonstration data.</b> These examples do not describe the connected system or prove that its controls are active.</div>;
  if (requiresBackend && snapshot.backendStatus === "connecting") return <div role="status" className="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2.5 text-xs text-muted">Connecting to the backend. Records and capability state have not been confirmed.</div>;
  if (requiresBackend && snapshot.backendStatus === "unavailable") {
    return <div role="status" className="mb-4 flex items-start gap-2 rounded-lg border border-warn-line bg-warn-soft px-3 py-2.5 text-xs text-warn"><WifiOff size={15} className="mt-px shrink-0" /><span><b>Backend unavailable.</b> Records on this page cannot be confirmed and may be stale.</span></div>;
  }
  if (record.status === "operational") return record.limitations || collection ? <div data-module-status="operational" role="note" className="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2.5 text-xs text-muted">{record.limitations && <><b className="font-semibold text-ink-2">Scope and limits</b> · {record.limitations}</>}{collection && <p className="mt-1">Recent view · up to 100 records per collection. {historyLink}</p>}</div> : null;
  if (record.status === "derived") {
    return <div data-module-status="derived" className="mb-4 flex items-start gap-2 text-[11px] text-muted"><Database size={13} className="mt-0.5 shrink-0 text-info" /><span><b className="font-semibold text-ink-2">Read-only view</b> · {record.source}{record.limitations && <span className="mt-1 block">{record.limitations}</span>}<span className="mt-1 block">Recent view · up to 100 records per collection. {historyLink}</span></span></div>;
  }
  const demo = record.status === "demonstration";
  return <div role="note" data-module-status={record.status} className={`mb-4 flex flex-col gap-1 rounded-lg border px-3 py-2.5 text-xs sm:flex-row sm:items-center sm:gap-3 ${demo ? "border-warn-line bg-warn-soft text-warn" : "border-line bg-surface-2 text-ink-2"}`}>
    <span className="flex items-center gap-2 font-semibold">{demo ? <AlertTriangle size={15} /> : <CircleDashed size={15} />}{demo ? "Demonstration data" : "Planned module"}</span>
    <span className={demo ? "text-ink-2" : "text-muted"}>{demo ? "Nothing on this page reflects or changes your live system." : "Not built yet; this page describes the intended design."}</span>
    <span className="rounded-full border border-current/30 px-2 py-0.5 text-[9px] font-bold uppercase tracking-wide sm:ml-auto">{record.phase}</span>
  </div>;
}
