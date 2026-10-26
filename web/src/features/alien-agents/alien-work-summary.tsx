"use client";
import Link from "next/link";
import { Bot, ArrowUpRight } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, Loading, Notice, StatusBadge } from "@/features/platform/shared";
import { useAlienInventory, type AlienInventory } from "./use-alien-inventory";
import { AlienAgentDot } from "./alien-agent-dot";
import { alienTaskStatus } from "./alien-view-model";

export function AlienWorkSummary({ projectID, inventory }: { projectID?: string; inventory?: AlienInventory }) {
  return inventory ? <AlienSummary projectID={projectID} inventory={inventory} /> : <ConnectedSummary projectID={projectID} />;
}
function ConnectedSummary({ projectID }: { projectID?: string }) {
  return <AlienSummary projectID={projectID} inventory={useAlienInventory()} />;
}
function AlienSummary({ projectID, inventory }: { projectID?: string; inventory: AlienInventory }) {
  const agents = { data: inventory.agents }, tasks = { data: inventory.tasks };
  const scoped = (tasks.data ?? []).filter((task) => !projectID || task.project_id === projectID);
  const participants = (agents.data ?? []).filter((agent) => !projectID || agent.project_ids.includes(projectID));
  return <Card className="my-4"><CardHeader><div className="flex items-center gap-2"><Bot size={17} className="text-accent-text" /><div><CardTitle>Alien Agent collaborators</CardTitle><p className="mt-1 text-xs text-muted">{agents.data && tasks.data ? `${participants.length} scoped guests · ${scoped.filter((task) => task.status === "awaiting_review").length} handoffs awaiting review` : "Loading saved collaborator records"}</p></div></div><Link href="/alien-agents" className="flex items-center gap-1 text-xs text-accent-text">Manage guests <ArrowUpRight size={13} /></Link></CardHeader><CardContent>
    <Notice error={inventory.error} />
    {!agents.data || !tasks.data ? <Loading label="Loading guest work" /> : !scoped.length ? <Empty title="No guest tasks assigned">External assistants can join with a scoped token. Registration alone does not start work.</Empty> : <div className="grid gap-2 md:grid-cols-2">{scoped.slice(0, 6).map((task) => <Link href={`/alien-agents#task=${encodeURIComponent(task.id)}`} key={task.id} className="rounded-md border border-line bg-surface-2 p-3 hover:border-accent"><div className="flex flex-wrap justify-between gap-2"><b className="flex items-center gap-2 text-xs text-ink"><AlienAgentDot active={participants.some((agent) => agent.id === task.agent_id && agent.status === "active") && task.status === "running" && task.lease_active === true} interrupted={task.status === "running" && task.lease_active === false} />{task.ref} · {task.title}</b><StatusBadge status={alienTaskStatus(task)} /></div><p className="mt-2 text-xs text-muted">{participants.find((agent) => agent.id === task.agent_id)?.name ?? "External collaborator"} · {task.collaborators.join(" + ")}</p></Link>)}</div>}
    <p className="mt-3 text-xs text-muted">Guest activity uses saved assignments and leases. External usage is client-reported and separate from native model billing.</p>
  </CardContent></Card>;
}
