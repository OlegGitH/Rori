"use client";

import Link from "next/link";
import {SessionWorkersPanel} from "./session-workers-panel";
import { useCallback, useEffect, useState } from "react";
import { CheckCheck, ClipboardCopy, KeyRound, Pause, Play, Plus, ShieldCheck, Users, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, field, label, Loading, loadSignedInRole, Notice, StatusBadge, textArea, useAction, useResource } from "@/features/platform/shared";
import { alienService } from "@/services/alien-agents";
import { projectService } from "@/services/projects";
import type { AlienAgent, AlienToken } from "@/types/alien-agents";
import { alienTaskStatus } from "./alien-view-model";
import { AlienAgentForm, AlienTaskForm } from "./alien-forms";
import { AlienAgentDot } from "./alien-agent-dot";
import { ProjectContextPanel, TaskHandover } from "./project-context-panel";

const loadRole = () => loadSignedInRole("Sign in to view Alien Agents.");

function AgentConnection({ agent }: { agent: AlienAgent }) {
  const load = useCallback(() => alienService.tokens(agent.id), [agent.id]);
  const tokens = useResource(load, 0);
  const action = useAction(tokens.reload);
  const [issued, setIssued] = useState<AlienToken | null>(null);
  const [hours, setHours] = useState(24);
  const [confirmRevoke, setConfirmRevoke] = useState(false);
  return <div className="mt-4 grid gap-3 rounded-md border border-line bg-surface-2 p-3">
    <Notice error={tokens.error || action.error} notice={action.notice} />
    <p className="text-xs text-muted">Guest tokens reach assigned tasks only. Copy into your assistant’s environment as JARVIS_ALIEN_TOKEN; they are never saved in browser storage.</p>
    <div className="flex flex-wrap items-end gap-2"><label className={label}>Expiry (hours)<input className={field} type="number" min={1} max={168} value={hours} onChange={(e) => setHours(Number(e.target.value))} /></label><Button disabled={!!action.busy || agent.status !== "active"} onClick={() => void action.run("issue", async () => setIssued(await alienService.issueToken(agent.id, hours)))}><KeyRound size={13} />Issue token</Button></div>
    {issued?.token && <div className="grid gap-2 rounded border border-warn-line bg-warn-soft p-3"><b className="text-xs text-ink">Shown once · expires {new Date(issued.expires_at).toLocaleString()}</b><code className="break-all text-xs text-ink">{issued.token}</code><div className="flex gap-2"><Button variant="outline" onClick={() => void action.run("copy", () => navigator.clipboard.writeText(issued.token!), "Copied. Store it securely in your assistant’s environment.")}><ClipboardCopy size={12} />Copy token</Button><Button variant="ghost" onClick={() => setIssued(null)}>Hide</Button></div></div>}
    {(tokens.data ?? []).filter((token) => !token.revoked_at).map((token) => <div className="flex flex-wrap items-center gap-2 text-xs text-muted" key={token.id}><code>{token.id.slice(0, 12)}</code><span>Expires {new Date(token.expires_at).toLocaleString()}</span><Button variant="ghost" disabled={!!action.busy} onClick={() => void action.run(token.id, async () => { await alienService.revokeToken(agent.id, token.id); if (issued?.id === token.id) setIssued(null); }, "Token revoked; its active leases were released.")}>Revoke</Button></div>)}
    <Link href="/docs/alien-agents" className="text-xs text-accent-text underline">Connection commands and assistant handoff guide</Link>
    {agent.status !== "revoked" && <div className="flex flex-wrap items-center gap-2 border-t border-line pt-3">{confirmRevoke ? <><span className="text-xs text-bad">Permanently revoke this guest?</span><Button variant="outline" disabled={!!action.busy} onClick={() => void action.run("revoke-agent", async () => { await alienService.status(agent.id,"revoked"); setIssued(null); setConfirmRevoke(false); }, "Guest permanently revoked; saved history retained.")}>Confirm revocation</Button><Button variant="ghost" onClick={() => setConfirmRevoke(false)}>Keep guest</Button></> : <Button variant="ghost" onClick={() => setConfirmRevoke(true)}>Revoke guest permanently</Button>}</div>}

  </div>;
}

function TaskInspector({ id, canReview, after, agents }: { id: string; canReview: boolean; after: () => Promise<void>; agents: AlienAgent[] }) {
  const load = useCallback(() => alienService.context(id), [id]);
  const context = useResource(load, 5000);
  const reload = context.reload;
  const action = useAction(useCallback(async () => { await reload(); await after(); }, [reload, after]));
  const [note, setNote] = useState("");
  const report = context.data?.entries.filter((entry) => entry.kind === "report").at(-1);
  return <Card><CardHeader><CardTitle>Saved context & handoff</CardTitle></CardHeader><CardContent>
    <Notice error={context.error || action.error} notice={action.notice} />
    {!context.data ? <Loading /> : <>
      <h3 className="text-sm font-semibold text-ink">{context.data.task.ref} · {context.data.task.title}</h3><p className="my-3 whitespace-pre-wrap text-sm text-ink-2">{context.data.task.instructions}</p>
      <ul className="mb-4 list-disc space-y-1 pl-5 text-xs text-muted">{context.data.task.criteria.map((criterion, index) => <li key={index}>{criterion}</li>)}</ul>
      <details className="mb-4 text-xs text-muted"><summary className="cursor-pointer font-semibold">Frozen context snapshot</summary><pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded bg-surface-2 p-3">{JSON.stringify(context.data.task.context, null, 2)}</pre></details>
      {context.data.project_context?.current && <p className="mb-4 text-xs text-muted">Latest project context: revision {context.data.project_context.current.version}. The frozen snapshot records the revision used by the last claim; rules published later take effect on the next claim.</p>}
      <div className="space-y-3">{context.data.entries.map((entry) => <section className="rounded border border-line bg-surface-2 p-3" key={entry.id}><div className="mb-2 flex flex-wrap justify-between gap-2 text-xs"><b className="capitalize text-ink">{entry.kind}</b><span className="text-muted">{new Date(entry.created_at).toLocaleString()}</span></div><p className="whitespace-pre-wrap text-sm text-ink-2">{entry.payload.summary || entry.payload.note || entry.payload.decision}</p>{entry.payload.runtime_manifest&&<p className="mt-2 break-words text-xs text-muted">Local runtime: {entry.payload.runtime_manifest.runtime} · {entry.payload.runtime_manifest.phase} · policy {entry.payload.runtime_manifest.policy_version} · {entry.payload.runtime_manifest.tokens_observed===undefined?"token usage unknown":`${entry.payload.runtime_manifest.tokens_observed.toLocaleString()} observed tokens`} · cash cost unreported</p>}{entry.payload.next_steps && <p className="mt-2 whitespace-pre-wrap text-xs text-muted">Next: {entry.payload.next_steps}</p>}{entry.payload.artifacts?.length ? <div className="mt-2 text-xs text-muted">Artifacts: {entry.payload.artifacts.join(" · ")}</div> : null}{entry.payload.tests?.length ? <div className="mt-2 text-xs text-muted">Reported tests: {entry.payload.tests.join(" · ")}</div> : null}{entry.kind === "report" && <p className="mt-2 text-xs text-muted">{entry.payload.usage_reported ? <>Client-reported usage: {(entry.payload.tokens ?? 0).toLocaleString()} tokens · ${(entry.payload.cost_usd ?? 0).toFixed(4)}. Not independently metered.</> : "Usage not reported · external assistant costs are not independently metered."}</p>}</section>)}</div>
      {!context.data.entries.length && <Empty title="No checkpoints yet">Connect your assistant, claim the task and save its progress.</Empty>}
      {canReview && context.data.task.status === "awaiting_review" && report && <div className="mt-4 grid gap-3"><p className="text-xs text-muted">Review the actual artifacts and test evidence before accepting. Acceptance makes this contribution retrievable by Rori; it does not deploy anything or certify every claim.</p><label className={label}>Review note<textarea className={textArea} maxLength={4000} value={note} onChange={(e) => setNote(e.target.value)} /></label><div className="flex flex-wrap gap-2"><Button disabled={!!action.busy} onClick={() => void action.run("accept", () => alienService.review(id, report.id, "accept", note, `${report.id}/accept`), "Handoff accepted and available to Rori memory.")}><CheckCheck size={13} />Accept handoff</Button><Button variant="outline" disabled={!!action.busy} onClick={() => void action.run("changes", () => alienService.review(id, report.id, "request_changes", note, `${report.id}/changes`), "Returned to the guest with saved review notes.")}>Request changes</Button></div></div>}
      {canReview && !["accepted", "canceled"].includes(context.data.task.status) && <Button className="mt-4" variant="ghost" disabled={!!action.busy} onClick={() => void action.run("cancel", () => alienService.cancel(id), "Task canceled; saved history retained.")}><X size={12} />Cancel assignment</Button>}
      {canReview && <TaskHandover key={`${id}/${context.data.task.agent_id}`} task={context.data.task} agents={agents} after={async () => { await reload(); await after(); }} />}
    </>}
  </CardContent></Card>;
}

export function AlienAgentsPage() {
  const agents = useResource(alienService.agents, 5000);
  const tasks = useResource(alienService.tasks, 5000);
  const portfolio = useResource(projectService.list, 30000);
  const role = useResource(loadRole, 0);
  const reloadAgents = agents.reload, reloadTasks = tasks.reload;
  const refresh = useCallback(async () => { await Promise.all([reloadAgents(), reloadTasks()]); }, [reloadAgents, reloadTasks]);
  const action = useAction(refresh);
  const [form, setForm] = useState<"agent" | "task" | null>(null);
  const [connection, setConnection] = useState("");
  const [selectedTask, setSelectedTask] = useState("");
  useEffect(() => {
    const selectFromLink = () => { const match=window.location.hash.match(/^#task=([A-Za-z0-9_-]{1,128})$/); if(match) setSelectedTask(match[1]); };
    const timer=window.setTimeout(selectFromLink,0);
    window.addEventListener("hashchange",selectFromLink);
    return () => {window.clearTimeout(timer);window.removeEventListener("hashchange",selectFromLink);};
  }, []);

  const [projectFilter, setProjectFilter] = useState("");
  const admin = role.data === "admin", canWrite = admin || role.data === "operator";
  const projects = portfolio.data?.projects ?? [];
  const projectName = (id: string) => projects.find((p) => p.id === id)?.title ?? id;
  const filteredTasks = (tasks.data ?? []).filter((task) => !projectFilter || task.project_id === projectFilter);
  return <>
    <PageHeader title="Alien Agents" description="Invite external assistants into scoped project work. Keep context, checkpoints and handoffs in Rori." actions={<div className="flex gap-2">{admin && <Button variant="outline" onClick={() => setForm("agent")}><Plus size={13} />Register guest</Button>}{canWrite && <Button disabled={!agents.data?.some((agent) => agent.status === "active")} onClick={() => setForm("task")}><Plus size={13} />Assign work</Button>}</div>} />
    <div className="mb-5 flex items-start gap-3 rounded-lg border border-line bg-surface-2 p-4"><ShieldCheck className="shrink-0 text-accent-text" size={20} /><p className="text-sm text-ink-2">Your guest uses its own assistant setup. Rori saves the task context and progress; the assistant must connect and execute the work. Tokens do not grant access to vault keys, other guests’ tasks, approvals or deployments. <Link href="/docs/alien-agents" className="text-accent-text underline">Read the guide</Link>.</p></div>
    <Notice error={agents.error || tasks.error || portfolio.error || role.error || action.error} notice={action.notice} />
    <SessionWorkersPanel admin={admin} canWrite={canWrite} />
    <ProjectContextPanel projects={projects} canWrite={canWrite} />
    {form === "agent" && admin && <div className="mb-5"><AlienAgentForm projects={projects} busy={!!action.busy} onClose={() => setForm(null)} onSave={(input) => void action.run("agent", async () => { await alienService.createAgent(input); setForm(null); }, "Guest registered. Issue a token to connect it.")} /></div>}
    {form === "task" && canWrite && <div className="mb-5"><AlienTaskForm agents={agents.data ?? []} projects={projects} busy={!!action.busy} onClose={() => setForm(null)} onSave={(input) => void action.run("assign", async () => { const result = await alienService.assign(input); setSelectedTask(result.id); setForm(null); }, "Task saved. Your guest can now claim it.")} /></div>}
    <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold text-ink"><Users size={16} />Guest collaborators</h2>
    {!agents.data ? <Loading /> : !agents.data.length ? <Empty title="No Alien Agents registered">Register Codex, Claude Code, Gemini CLI or another client, then grant its projects.</Empty> : <div className="mb-6 grid gap-4 lg:grid-cols-2">{agents.data.map((agent) => <Card key={agent.id}><CardHeader><div className="flex items-center gap-2"><AlienAgentDot className="size-6" label={`Alien Agent · ${agent.name}`} /><div><CardTitle>{agent.name}</CardTitle><p className="mt-1 text-xs text-muted">{agent.ref} · {agent.provider} · {agent.runtime}{agent.model ? ` · ${agent.model}` : ""}</p></div></div><StatusBadge status={agent.status} /></CardHeader><CardContent><div className="mb-3 flex flex-wrap gap-2">{agent.project_ids.map((id) => <Link href={`/projects/${id}`} className="rounded border border-line px-2 py-1 text-xs text-ink-2" key={id}>{projectName(id)}</Link>)}</div><p className="text-xs text-muted">{agent.max_concurrency} concurrent task{agent.max_concurrency === 1 ? "" : "s"} · identity declared by administrator</p>
      {admin && <div className="mt-3 flex flex-wrap gap-2"><Button variant="outline" onClick={() => setConnection(connection === agent.id ? "" : agent.id)}><KeyRound size={13} />Connection</Button>{agent.status !== "revoked" && <Button variant="ghost" disabled={!!action.busy} onClick={() => void action.run(agent.id, () => alienService.status(agent.id, agent.status === "active" ? "suspended" : "active"), agent.status === "active" ? "Suspended; active leases released." : "Agent restored.")}>{agent.status === "active" ? <Pause size={12} /> : <Play size={12} />}{agent.status === "active" ? "Suspend" : "Restore"}</Button>}</div>}
      {admin && connection === agent.id && <AgentConnection agent={agent} />}
    </CardContent></Card>)}</div>}
    <div className="mb-3 flex flex-wrap items-center justify-between gap-3"><h2 className="text-sm font-semibold text-ink">Assignments · {filteredTasks.length}</h2><label className={label}>Project filter<select className={field} value={projectFilter} onChange={(e) => setProjectFilter(e.target.value)}><option value="">All projects</option>{projects.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}</select></label></div>
    <p className="mb-4 text-xs text-muted">This board polls the latest 100 assignments. <Link prefetch={false} href={`/records?resource=alien_tasks${projectFilter ? `&project_id=${encodeURIComponent(projectFilter)}` : ""}`} className="font-semibold text-accent-text underline">Browse complete assignment history</Link> for older records, status filters and saved metadata. Open an assignment for its frozen context and handover.</p>
    {!tasks.data ? <Loading /> : !filteredTasks.length ? <Empty title="No guest assignments">Assign a new task or continue a saved work item with its existing context.</Empty> : <div className="mb-5 grid gap-3 md:grid-cols-2 xl:grid-cols-3">{filteredTasks.map((task) => <button key={task.id} className={`rounded-lg border p-4 text-left transition hover:border-accent ${selectedTask === task.id ? "border-accent bg-accent-soft" : "border-line bg-surface"}`} onClick={() => {setSelectedTask(task.id);window.history.replaceState(null,"",`#task=${task.id}`);}}><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><code className="text-xs text-muted">{task.ref}</code><StatusBadge status={alienTaskStatus(task)} /></div><h3 className="text-sm font-semibold text-ink">{task.title}</h3><p className="mt-2 text-xs text-muted">{projectName(task.project_id)} · {agents.data?.find((a) => a.id === task.agent_id)?.name ?? task.agent_id}</p><p className="mt-2 text-xs capitalize text-ink-2">Team: {task.collaborators.join(" + ")}</p>{task.lease_until && <p className="mt-2 text-xs text-muted">Lease ends {new Date(task.lease_until).toLocaleString()}</p>}</button>)}</div>}
    {selectedTask && <TaskInspector key={selectedTask} id={selectedTask} canReview={canWrite} after={refresh} agents={agents.data ?? []} />}
  </>;
}
