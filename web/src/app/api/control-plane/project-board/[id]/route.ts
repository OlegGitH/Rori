import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { BackendApproval, BackendDecision, BackendDeviceJob, BackendJob, BackendObjective, BackendProject, BackendRun, ProjectUsage } from "@/services/backend-types";
import type { WorkRecord } from "@/types/work";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

async function list<T>(resource: string, projectID: string) {
  return jarvisAPI<T[]>(`/v1/${resource}?project_id=${encodeURIComponent(projectID)}&limit=100`);
}

export async function GET(_: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  try {
    const project = await jarvisAPI<BackendProject>(`/v1/projects/${encodeURIComponent(id)}`);
    const [objectives, work, runs, jobs, decisions, allApprovals, deviceJobs, usage] = await Promise.all([
      list<BackendObjective>("objectives", project.id),
      list<WorkRecord>("work-items", project.id),
      list<BackendRun>("runs", project.id),
      list<BackendJob>("jobs", project.id),
      list<BackendDecision>("decisions", project.id),
      jarvisAPI<BackendApproval[]>("/v1/approvals?status=pending&limit=100"),
      list<BackendDeviceJob>("device-jobs", project.id),
      jarvisAPI<ProjectUsage>(`/v1/projects/${encodeURIComponent(project.id)}/usage`),
    ]);
    const approvals = allApprovals.filter((approval) => {
      const linkedProject = typeof approval.proposal.project_id === "string" ? approval.proposal.project_id : "";
      return linkedProject === project.id || linkedProject === project.ref;
    });
    return NextResponse.json({ project, objectives, work, runs, jobs, decisions, approvals, deviceJobs, usage }, { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof JarvisAPIError ? error.status : 503;
    return NextResponse.json({ error: error instanceof Error ? error.message : "Project board unavailable" }, { status });
  }
}
