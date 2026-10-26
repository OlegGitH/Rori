import { NextResponse } from "next/server";
import type { BackendApproval, BackendArtifact, BackendDecision, BackendDevice, BackendDeviceJob, BackendDeviceReceipt, BackendEvidence, BackendEvent, BackendJob, BackendObjective, BackendProject, BackendResult, BackendRun, BackendSession } from "@/services/backend-types";
import { mapSnapshot } from "@/services/control-plane-mapper";
import type { TrustScore } from "@/types/control-plane";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

interface SnapshotResponse {
	projects: BackendProject[]; objectives: BackendObjective[]; runs: BackendRun[]; jobs: BackendJob[];
	decisions: BackendDecision[]; approvals: BackendApproval[]; sessions: BackendSession[]; results: BackendResult[];
	evidence: BackendEvidence[]; artifacts: BackendArtifact[]; devices: BackendDevice[]; device_jobs: BackendDeviceJob[];
	device_receipts: BackendDeviceReceipt[]; events: BackendEvent[]; trust?: TrustScore[];
	project_usage: Array<{
		project_id: string; project_ref: string; project_title: string; input_tokens: number; output_tokens: number;
		total_tokens: number; estimated_cost_usd: number; orchestrator: string; workflow_engine: string; workflow_types: string[];
	}>;
}

export async function GET() {
  try {
		const data = await jarvisAPI<SnapshotResponse>("/v1/control-plane/snapshot");
		const { projects, objectives, runs, jobs, decisions, approvals, sessions, results, evidence, artifacts, devices, events } = data;
		const deviceJobs = data.device_jobs;
		const deviceReceipts = data.device_receipts;
		const snapshot = mapSnapshot({
			projects, objectives, runs, jobs, events, decisions, approvals, devices, deviceJobs, sessions, results, evidence, artifacts, deviceReceipts, trust: data.trust ?? [],
			totals: { sessions: sessions.length, runs: runs.length, jobs: jobs.length, decisions: decisions.length, results: results.length, evidence: evidence.length, artifacts: artifacts.length, devices: devices.length, deviceJobs: deviceJobs.length },
		});
		snapshot.projectUsage = data.project_usage;
		return NextResponse.json(snapshot, { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const message = error instanceof Error ? error.message : "Rori backend unavailable";
    return NextResponse.json({ error: message }, { status: error instanceof JarvisAPIError ? error.status : 503, headers: { "Cache-Control": "no-store" } });
  }
}
