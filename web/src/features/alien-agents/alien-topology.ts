import type { AlienAgent, AlienTask } from "@/types/alien-agents";

export interface AlienTopologyMember { agent: AlienAgent; tasks: AlienTask[]; roles: string[]; leaseActive: boolean; interrupted: boolean; label: string; href: string }
export function alienTopologyMembers(agents: AlienAgent[], tasks: AlienTask[], projectID?: string): AlienTopologyMember[] {
  return agents.filter((agent) => !projectID || agent.project_ids.includes(projectID)).map((agent) => {
    const own = tasks.filter((task) => task.agent_id === agent.id && (!projectID || task.project_id === projectID));
    const open = own.filter((task) => !["accepted", "canceled"].includes(task.status));
    const leaseActive = agent.status === "active" && open.some((task) => task.status === "running" && task.lease_active === true);
    const interrupted = agent.status === "active" && !leaseActive && open.some((task) => task.status === "running" && task.lease_active === false);
    const label = agent.status !== "active" ? agent.status : leaseActive ? "active task lease" : interrupted ? "awaiting resume" : open.some((task) => task.status === "awaiting_review") ? "awaiting review" : open.some((task) => task.status === "queued") ? "queued assignment" : "registered · no active lease";
    const selected = open.find((task) => task.status === "running" && task.lease_active) ?? open[0] ?? own[0];
    return { agent, tasks: own, roles: [...new Set(open.flatMap((task) => task.collaborators))], leaseActive, interrupted, label, href: selected ? `/alien-agents#task=${encodeURIComponent(selected.id)}` : "/alien-agents" };
  });
}
