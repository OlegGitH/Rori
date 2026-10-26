"use client";
import Link from "next/link";
import { useState } from "react";
import { ArrowLeft, ArrowRight, Database, ExternalLink, RefreshCw, Search } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { historyResources, historyRecordLink, historyRecordTitle, type HistoryFilter, type HistoryResource } from "@/services/record-history";
import { useRecordHistory } from "./use-record-history";
const name = (value: string) => value.replaceAll("_", " ");
export function RecordHistoryPage({ initialResource = "projects", initialProject = "", initialQuery = "" }: { initialResource?: string; initialProject?: string; initialQuery?: string }) {
  const [draft, setDraft] = useState<HistoryFilter>({ resource: historyResources.includes(initialResource as HistoryResource) ? initialResource as HistoryResource : "projects", project_id: initialProject, query: initialQuery, status: "", limit: 50 });
  const history = useRecordHistory(draft);
  const page = history.page;
  return <>
    <PageHeader eyebrow="Observability / Saved records" title="Record History" description="Search and page through saved organization records beyond the dashboard’s recent-record window. Filters below control this view; the dashboard project selector does not." status={`Page ${history.pageNumber}`} actions={<Button variant="outline" onClick={history.refresh}><RefreshCw size={14} />Start fresh</Button>} />
    <form onSubmit={event => { event.preventDefault(); history.apply({ ...draft, query: draft.query.trim(), project_id: draft.project_id.trim(), status: draft.status.trim() }); }} className="mb-4 grid min-w-0 gap-3 rounded-lg border border-line bg-surface p-4 sm:grid-cols-2 xl:grid-cols-6">
      <label className="grid gap-1 text-xs text-ink-2">Collection<select aria-label="Record collection" value={draft.resource} onChange={event => setDraft({ ...draft, resource: event.target.value as HistoryResource })} className="min-w-0 rounded border border-line bg-surface px-2 py-2">{historyResources.map(resource => <option key={resource} value={resource}>{name(resource)}</option>)}</select></label>
      <label className="grid gap-1 text-xs text-ink-2 xl:col-span-2">Search<input aria-label="Search saved records" value={draft.query} onChange={event => setDraft({ ...draft, query: event.target.value })} maxLength={512} placeholder="Title, message, reference or ID" className="min-w-0 rounded border border-line bg-surface px-2 py-2" /></label>
      <label className="grid gap-1 text-xs text-ink-2">Project ID or reference<input value={draft.project_id} onChange={event => setDraft({ ...draft, project_id: event.target.value })} maxLength={128} placeholder="All projects" className="min-w-0 rounded border border-line bg-surface px-2 py-2" /></label>
      <label className="grid gap-1 text-xs text-ink-2">Status<input value={draft.status} onChange={event => setDraft({ ...draft, status: event.target.value })} maxLength={128} placeholder="Any status" className="min-w-0 rounded border border-line bg-surface px-2 py-2" /></label>
      <div className="flex flex-wrap items-end gap-2"><label className="grid min-w-0 gap-1 text-xs text-ink-2">Page size<select value={draft.limit} onChange={event => setDraft({ ...draft, limit: Number(event.target.value) })} className="rounded border border-line bg-surface px-2 py-2">{[25, 50, 100].map(value => <option key={value}>{value}</option>)}</select></label><Button type="submit"><Search size={14} />Apply filters</Button></div>
    </form>
    <section aria-label="Saved history results" className="min-w-0 overflow-hidden rounded-lg border border-line bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3"><h2 className="flex items-center gap-2 text-sm font-semibold capitalize"><Database size={16} />{name(history.filter.resource)} history</h2><span className="text-xs text-muted">{page ? `${page.items.length} records on this page` : history.loading ? "Loading…" : "No page loaded"}</span></div>
      {history.error && <div role="alert" className="p-4 text-sm text-bad">{history.error}<button onClick={history.refresh} className="ml-3 underline">Retry from first page</button></div>}
      {history.loading && <p role="status" className="p-6 text-sm text-muted">Loading saved records…</p>}
      {page && <>
        <p className="border-b border-line px-4 py-3 text-xs text-muted">Traversal started {new Date(page.as_of).toLocaleString()}. Newer inserts appear after Start fresh. Records can still be updated or removed while you browse; this is not an immutable backup.</p>
        {page.items.length === 0 ? <p className="p-6 text-sm text-muted">No saved records match these filters.</p> : <ol className="divide-y divide-line">{page.items.map(record => {
          const href = historyRecordLink(history.filter.resource, record);
          return <li key={record.id} data-record-id={record.id} className="min-w-0 p-4"><div className="flex flex-wrap items-start justify-between gap-2"><div className="min-w-0 flex-1"><p className="break-all font-mono text-[10px] text-muted">{record.ref ?? record.id}</p><h3 className="mt-1 break-words text-sm font-semibold text-ink">{historyRecordTitle(record)}</h3></div>{href && <Link prefetch={false} href={href} className="inline-flex items-center gap-1 text-xs font-semibold text-accent-text">Related view <ExternalLink size={12} /></Link>}</div><div className="mt-2 flex flex-wrap gap-3 text-xs text-muted"><time dateTime={record.created_at}>{new Date(record.created_at).toLocaleString()}</time>{typeof record.status === "string" && <span>{record.status}</span>}</div><details className="mt-3 min-w-0 text-xs"><summary className="cursor-pointer font-semibold text-ink-2">Inspect saved record</summary><pre className="mt-2 max-h-96 overflow-auto whitespace-pre-wrap break-all rounded bg-surface-2 p-3">{JSON.stringify(record, null, 2)}</pre></details></li>;
        })}</ol>}
      </>}
      <nav aria-label="History pages" className="flex flex-wrap items-center justify-between gap-3 border-t border-line px-4 py-3"><Button variant="outline" onClick={history.previous} disabled={history.loading || history.pageNumber === 1}><ArrowLeft size={14} />Previous</Button><span aria-live="polite" className="text-xs text-muted">Page {history.pageNumber}{page && !page.has_more ? " · End of matching history" : ""}</span><Button variant="outline" onClick={history.next} disabled={history.loading || !page?.has_more}>Older records <ArrowRight size={14} /></Button></nav>
    </section>
  </>;
}
