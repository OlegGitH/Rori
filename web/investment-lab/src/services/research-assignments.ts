export interface ResearchAssignment {
  id: string;
  ref: string;
  title: string;
  work_id: string;
  status: string;
  report: { summary: string; next_steps: string; usage_reported: boolean } | null;
}
export interface ResearchQueue {
  assignments: ResearchAssignment[];
  available: boolean;
}
type Backend = (path: string) => Promise<Response>;
const statuses = new Set(["queued", "running", "awaiting_review", "accepted", "canceled"]);

// Project/card checks are repeated before projecting the minimum public view.
// Frozen context, leases, tokens and unrelated assignments never reach the board.
export async function loadResearchAssignments(backend: Backend, project: string, ideaIDs: string[]): Promise<ResearchQueue> {
  try {
    const response = await backend("/v1/alien-tasks");
    if (!response.ok) throw new Error("Assignments unavailable");
    const rows: unknown = await response.json();
    if (!Array.isArray(rows)) throw new Error("Invalid assignment response");
    const allowed = new Set(ideaIDs);
    const tasks = rows.filter((row) => row && row.project_id === project && allowed.has(row.work_id)
      && typeof row.id === "string" && /^[A-Za-z0-9_-]{1,128}$/.test(row.id)
      && typeof row.ref === "string" && typeof row.title === "string" && statuses.has(row.status)).slice(0, 10);
    let available = true;
    const assignments = await Promise.all(tasks.map(async (task): Promise<ResearchAssignment> => {
      const assignment: ResearchAssignment = { id: task.id, ref: task.ref, title: task.title, work_id: task.work_id, status: task.status, report: null };
      try {
        const detail = await backend(`/v1/alien-tasks/${task.id}`);
        if (!detail.ok) throw new Error("Report unavailable");
        const bundle = await detail.json();
        if (bundle.task?.id !== task.id || bundle.task?.project_id !== project || bundle.task?.work_id !== task.work_id
          || !Array.isArray(bundle.entries)) throw new Error("Invalid report context");
        const report = bundle.entries.filter((entry: { kind: string; payload?: { summary?: unknown } }) => entry.kind === "report" && typeof entry.payload?.summary === "string").at(-1);
        if (report) assignment.report = { summary: report.payload.summary, next_steps: typeof report.payload.next_steps === "string" ? report.payload.next_steps : "", usage_reported: report.payload.usage_reported === true };
      } catch { available = false; }
      return assignment;
    }));
    return { assignments, available };
  } catch { return { assignments: [], available: false }; }
}
