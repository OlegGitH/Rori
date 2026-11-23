"use client";

import Link from "next/link";
import { ProjectAccessControl } from "./project-access-control";
import { ProjectNotifications } from "./project-notifications";
import { AlienWorkSummary } from "@/features/alien-agents/alien-work-summary";
import {
  ArrowLeft, ArrowUpRight, CheckCircle2, CircleDollarSign, ClipboardCheck, ClipboardList,
  Clock3, ListTodo, RefreshCw, Search, Workflow, type LucideIcon,
} from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { CreateWorkButton } from "@/features/work/create-work-dialog";
import type { ProjectRunUsage } from "@/services/backend-types";
import { boardColumns, boardIcons, boardSeverity, boardWords, formatBoardMoney, formatBoardTokens, type BoardItem } from "./project-board-model";
import { useProjectBoard } from "./use-project-board";

export function ProjectBoardPage({ id }: { id: string }) {
  const { board, loading, error, query, setQuery, selectProject, load, allItems, items, counts, runUsage, finished, completion, unpriced } = useProjectBoard(id);

  if (!board && loading) return <div className="grid min-h-[50vh] place-items-center text-sm text-muted">Loading project work board…</div>;
  if (!board) return <div role="alert" className="rounded border border-bad-line bg-bad-soft p-4 text-sm text-bad">{error || "Project board unavailable"}</div>;

  return <>
    <PageHeader
      eyebrow={`${board.project.ref} / Work board`}
      title={board.project.title}
      description="Follow planned work through durable execution, explicit approval, and completion. Statuses come from saved backend records."
      status={loading ? "Refreshing" : `${allItems.length} linked records`}
      actions={<div className="flex flex-wrap gap-2"><Link href="/projects"><Button variant="outline"><ArrowLeft size={13} />Projects</Button></Link><Button variant="outline" onClick={() => void load()} disabled={loading}><RefreshCw size={13} className={loading ? "animate-spin" : ""} />Refresh</Button>{board.project.application_url && <a href={board.project.application_url} target="_blank" rel="noreferrer" className="inline-flex h-9 items-center justify-center rounded-md border border-line-strong bg-surface px-3 text-xs font-semibold text-ink-2 hover:bg-surface-2">Open application <ArrowUpRight size={13} className="ml-2" /></a>}<Link href="/dashboard" onClick={() => selectProject(board.project.id)}><Button>Project dashboard</Button></Link><CreateWorkButton projectID={board.project.id} label="Add task" /></div>}
    />

    {error && <div role="alert" className="mb-4 rounded border border-warn-line bg-warn-soft p-3 text-xs text-warn">Showing the last loaded board. Refresh failed: {error}</div>}

    <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <Metric icon={CheckCircle2} label="Project completion" value={`${completion}%`} detail={`${counts.done} done · ${finished} terminal`} tone="emerald" />
      <Metric icon={ClipboardCheck} label="Waiting approval" value={String(counts.approval)} detail="Explicit owner decision required" tone="violet" />
      <Metric icon={Workflow} label="Model tokens" value={formatBoardTokens(board.usage.totals.total_tokens)} detail={`${formatBoardTokens(board.usage.totals.input_tokens)} in · ${formatBoardTokens(board.usage.totals.output_tokens)} out`} tone="blue" />
      <Metric icon={CircleDollarSign} label="Estimated model spend" value={formatBoardMoney(board.usage.totals.estimated_cost_usd)} detail={unpriced ? `${formatBoardTokens(unpriced)} tokens not priced` : "All saved tokens priced"} tone="amber" />
    </div>

    <ProjectAccessControl key={board.project.id} projectID={board.project.id} />
    <ProjectNotifications key={`notifications-${board.project.id}`} projectID={board.project.id} />
    <AlienWorkSummary projectID={board.project.id} />
    <Card className="mb-4 overflow-hidden">
      <CardHeader><div><CardTitle>Execution provenance</CardTitle><p className="mt-1 text-[10px] text-muted">Shows what actually coordinates this project and what is merely available elsewhere.</p></div><Badge severity="safe">Backend-derived</Badge></CardHeader>
      <CardContent className="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-5">
        <RuntimeCell label="Primary orchestrator" value={board.usage.orchestration.orchestrator} detail="Plans, delegates, critiques, finalizes" state="active" />
        <RuntimeCell label="Workflow engine" value={board.usage.orchestration.workflow_engine} detail={board.usage.orchestration.workflow_types.join(" · ") || "No workflows launched"} state="active" />
        <RuntimeCell label="OpenClaw" value={board.usage.orchestration.openclaw ? "Connected" : "Not configured"} detail="No project executions attributed" state={board.usage.orchestration.openclaw ? "active" : "inactive"} />
        <RuntimeCell label="Hermes" value={board.usage.orchestration.hermes ? "Connected" : "Not configured"} detail="No project executions attributed" state={board.usage.orchestration.hermes ? "active" : "inactive"} />
        <RuntimeCell label="Usage rate card" value={board.usage.rate_card} detail={board.usage.cost_note} state="estimate" />
      </CardContent>
    </Card>

    <div className="mb-3 flex flex-wrap items-center gap-3 rounded-lg border border-line bg-surface p-3">
      <div className="relative min-w-64 flex-1"><Search size={14} className="absolute left-3 top-2.5 text-faint" /><input aria-label="Filter project work" value={query} onChange={(event) => setQuery(event.target.value)} className="h-9 w-full rounded-md border border-line-strong bg-surface pl-9 pr-3 text-xs outline-none focus:border-accent" placeholder="Filter tasks, approvals, missions, references…" /></div>
      <span className="text-[10px] text-muted">{items.length} shown · refreshed every 5 seconds · move work by changing its durable status</span>
    </div>

    <div className="overflow-x-auto pb-3">
      <div className="grid min-w-[1420px] grid-cols-5 items-start gap-3">
        {boardColumns.map((column) => {
          const ColumnIcon = column.icon;
          const columnItems = items.filter((item) => item.column === column.id);
          return <section key={column.id} aria-label={column.label} className="min-h-[28rem] rounded-lg border border-line bg-surface-3">
            <header className="flex items-start gap-2 border-b border-line px-3 py-3"><span className="grid size-7 shrink-0 place-items-center rounded bg-surface text-ink-2"><ColumnIcon size={14} /></span><div><h2 className="text-xs font-bold uppercase tracking-wide text-ink-2">{column.label}</h2><p className="mt-1 text-[9px] text-muted">{column.description}</p></div><Badge className="ml-auto" severity={column.id === "blocked" ? "critical" : column.id === "active" ? "warning" : column.id === "approval" ? "restricted" : column.id === "done" ? "safe" : "inactive"}>{columnItems.length}</Badge></header>
            <div className="space-y-2 p-2">{columnItems.length === 0 && <div className="rounded border border-dashed bg-ink/60 p-6 text-center text-[10px] text-faint">No matching records</div>}{columnItems.map((item) => <BoardCard key={`${item.kind}-${item.id}`} item={item} usage={item.runID ? runUsage.get(item.runID) : undefined} />)}</div>
          </section>;
        })}
      </div>
    </div>
  </>;
}

function Metric({ icon: Icon, label, value, detail, tone }: { icon: LucideIcon; label: string; value: string; detail: string; tone: "emerald" | "violet" | "blue" | "amber" }) {
  const colors = { emerald: "bg-ok-soft text-ok", violet: "bg-violet-soft text-violet", blue: "bg-accent-soft text-accent-text", amber: "bg-warn-soft text-warn" };
  return <Card><CardContent className="flex items-center gap-3 p-4"><span className={`grid size-10 shrink-0 place-items-center rounded-md ${colors[tone]}`}><Icon size={18} /></span><div className="min-w-0"><span className="block text-[9px] font-bold uppercase tracking-[.12em] text-muted">{label}</span><b className="mt-0.5 block text-xl text-ink">{value}</b><span className="block truncate text-[9px] text-muted">{detail}</span></div></CardContent></Card>;
}

function RuntimeCell({ label, value, detail, state }: { label: string; value: string; detail: string; state: "active" | "inactive" | "estimate" }) {
  return <div className="rounded-md border border-line bg-surface-2 p-3"><div className="flex items-center gap-2"><span className={`relative size-2 rounded-full ${state === "active" ? "live-status-dot bg-ok-fill text-ok" : state === "estimate" ? "bg-warn-fill" : "bg-faint"}`} /><span className="text-[9px] font-bold uppercase tracking-wide text-muted">{label}</span></div><b className="mt-2 block text-xs text-ink">{value}</b><p className="mt-1 line-clamp-2 text-[9px] leading-4 text-muted">{detail}</p></div>;
}

function BoardCard({ item, usage }: { item: BoardItem; usage?: ProjectRunUsage }) {
  const Icon = boardIcons[item.kind] ?? ClipboardList;
  return <article className="rounded-md border border-line bg-surface p-3 shadow-sm">
    <div className="flex items-start gap-2"><span className="grid size-7 shrink-0 place-items-center rounded bg-surface-3 text-ink-2"><Icon size={13} /></span><div className="min-w-0 flex-1"><div className="flex items-center gap-1"><span className="font-mono text-[8px] text-faint">{item.ref}</span><Badge className="ml-auto" severity={boardSeverity(item.status)}>{boardWords(item.status)}</Badge></div><Link href={item.href} className="mt-1 block text-xs font-semibold leading-4 text-ink hover:text-accent">{item.title}</Link></div></div>
    <p className="mt-2 line-clamp-3 text-[9px] leading-4 text-muted">{item.detail || `${item.kind} record`}</p>
    <div className="mt-3 rounded border border-line bg-surface-2 px-2 py-1.5"><div className="flex items-center gap-1.5 text-[8px] text-muted"><Workflow size={10} /><span>{item.orchestration}</span></div>{usage && <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 font-mono text-[8px] text-muted"><span>{formatBoardTokens(usage.total_tokens)} tok</span><span>{formatBoardMoney(usage.estimated_cost_usd)}</span><span className="max-w-36 truncate">{usage.models.join(", ") || usage.workflow_type}</span></div>}</div>
    <div className="mt-3 flex items-center border-t pt-2"><span className="text-[8px] font-semibold uppercase text-faint">{item.kind}</span><span className="ml-2 flex items-center gap-1 text-[8px] text-faint"><Clock3 size={9} />{new Date(item.updatedAt).toLocaleDateString()}</span><Link href={item.href} className="ml-auto text-accent-text" aria-label={`Open ${item.ref}`}><ArrowUpRight size={13} /></Link>{item.secondaryHref && <Link href={item.secondaryHref} className="ml-2 text-muted" aria-label={`Inspect execution for ${item.ref}`}><ListTodo size={13} /></Link>}</div>
  </article>;
}
