"use client";
import { useResource } from "@/features/platform/shared";
import { alienService } from "@/services/alien-agents";
import type { AlienAgent, AlienTask } from "@/types/alien-agents";

export interface AlienInventory { agents: AlienAgent[] | null; tasks: AlienTask[] | null; error: string }
/** Parent dashboards share this inventory with summary and topology. */
export function useAlienInventory(): AlienInventory {
  const agents = useResource(alienService.agents, 10000);
  const tasks = useResource(alienService.tasks, 10000);
  return { agents: agents.data, tasks: tasks.data, error: agents.error || tasks.error };
}
