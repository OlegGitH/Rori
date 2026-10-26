export type WorkKind = "project" | "task" | "subtask" | "input";
export interface WorkBrief {
  outcome: string; context: string; criteria: string[]; scope: string; exclusions: string;
  constraints: string; deliverable: string; audience: string; examples: string;
  priority: "low" | "normal" | "high"; target_date: string;
  uncertainty: "report_blockers" | "state_assumptions";
  source: string; content: string; sensitivity: "public" | "internal" | "confidential";
  input_ids: string[];
}
export interface CreateWork {
  kind: WorkKind; title: string; project_id: string; parent_id: string; brief: WorkBrief;
}
export interface WorkRecord extends Omit<CreateWork, "project_id" | "parent_id"> {
  id: string; ref: string; project_id: string | null; parent_id: string | null;
  prompt: string; created_by: string; created_at: string; run_id: string | null; status: string;
}
export interface WorkRun { id: string; session_id: string; status: string; workflow_id: string }
export const emptyBrief = (): WorkBrief => ({
  outcome: "", context: "", criteria: [], scope: "", exclusions: "", constraints: "",
  deliverable: "", audience: "", examples: "", priority: "normal", target_date: "",
  uncertainty: "report_blockers", source: "", content: "", sensitivity: "internal", input_ids: [],
});
