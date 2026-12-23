"use client";
import Link from "next/link";
import { ExternalLink, FileCheck2 } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Empty } from "@/features/platform/shared";
import type { ProjectScanReport } from "@/types/project-scans";

export function ScanReports({ reports }: { reports: ProjectScanReport[] }) {
  return <Card><CardHeader><CardTitle>Saved scan reports</CardTitle><span className="text-xs text-muted">Latest 50 · persisted in PostgreSQL</span></CardHeader>
    <CardContent>{reports.length === 0 ? <Empty title="No scans recorded yet">Select projects and click Scan now. Scheduled scans run while the backend is online.</Empty> : <div className="space-y-3">{reports.map((report) => <details key={report.id} className="rounded-md border border-line bg-surface-2 p-4">
      <summary className="cursor-pointer list-none"><div className="flex flex-wrap items-center gap-3"><FileCheck2 size={16} className="text-accent-text" /><span className="font-semibold text-ink">{report.agent_name}</span><Badge severity={report.status === "healthy" ? "safe" : report.status === "failed" ? "critical" : "warning"}>{report.status === "healthy" ? "No flags in checked records" : report.status === "failed" ? "Scan failed" : "Needs attention"}</Badge><span className="ml-auto text-xs text-muted">{new Date(report.completed_at).toLocaleString()}</span></div><p className="mt-2 text-xs text-muted">{report.projects.length} projects · expand for observations and references</p></summary>
      <div className="mt-4 space-y-3">{report.error && <p className="text-sm text-bad">{report.error}</p>}{report.projects.map((project) => <div key={project.project_id} className="rounded-md border border-line bg-surface p-4">
        <Link className="inline-flex items-center gap-2 text-sm font-semibold text-accent-text hover:underline" href={`/projects/${project.project_id}`}>{project.ref} · {project.title}<ExternalLink size={12} /></Link>
        <p className={`mt-2 text-sm ${project.status === "attention" ? "text-warn" : "text-ink-2"}`}>{project.summary}</p>
        {project.record_ids.length > 0 && <p className="mt-2 break-all text-xs text-muted">Supporting record IDs (up to 20): {project.record_ids.join(", ")}</p>}
      </div>)}<p className="break-all font-mono text-[10px] text-faint">Report {report.id} · watcher {report.agent_id} · scanner model tokens: 0 · scanner model cost: $0</p></div>
    </details>)}</div>}</CardContent>
  </Card>;
}
