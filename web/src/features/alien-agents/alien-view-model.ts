import type { AlienTask } from "@/types/alien-agents";
// The database computes lease_active; the UI never infers presence from an
// enabled profile or its own clock.
export function alienTaskStatus(task: AlienTask) {
  return task.status === "running" && task.lease_active === false ? "awaiting_resume" : task.status;
}
