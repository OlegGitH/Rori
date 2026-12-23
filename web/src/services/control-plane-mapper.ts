import { hasFreshHeartbeat } from "@/lib/heartbeat";
import { createHash } from "node:crypto";
import type { ActivityEvent, Agent, ControlPlaneSnapshot, DecisionCertificate, Mission, Severity, TrustScore } from "@/types/control-plane";
import type { BackendApproval, BackendArtifact, BackendDecision, BackendDevice, BackendDeviceJob, BackendDeviceReceipt, BackendEvidence, BackendEvent, BackendJob, BackendObjective, BackendProject, BackendResult, BackendRun, BackendSession } from "./backend-types";

const clipped = (value: string, size = 68) => value.length > size ? `${value.slice(0, size - 1)}…` : value;
const elapsed = (date: string) => {
  const seconds = Math.max(0, Math.floor((Date.now() - new Date(date).getTime()) / 1000));
  if (seconds < 60) return `${seconds}s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h`;
  return `${Math.floor(seconds / 86400)}d`;
};
const severity = (outcome: BackendEvent["outcome"]): Severity => outcome === "failed" ? "critical" : outcome === "canceled" ? "elevated" : outcome === "requested" ? "warning" : "safe";
const eventRisk = (event: BackendEvent) => event.outcome === "failed" ? 82 : event.outcome === "canceled" ? 58 : event.outcome === "requested" ? 35 : event.type.startsWith("model.") ? 18 : 12;

export function mapSnapshot(input: {
  runs: BackendRun[]; jobs: BackendJob[]; events: BackendEvent[]; decisions: BackendDecision[]; approvals: BackendApproval[];
	devices: BackendDevice[]; deviceJobs: BackendDeviceJob[];
  projects?: BackendProject[]; objectives?: BackendObjective[]; sessions?: BackendSession[]; results?: BackendResult[]; evidence?: BackendEvidence[]; artifacts?: BackendArtifact[]; deviceReceipts?: BackendDeviceReceipt[];
  trust?: TrustScore[];
  totals: ControlPlaneSnapshot["totals"];
}): ControlPlaneSnapshot {
  const scores = new Map((input.trust ?? []).map((score) => [score.id, score]));
  // Risk and trust come from the backend's scoring; an identity it has not
  // scored shows no number rather than an invented one.
  const scored = (id: string) => { const score = scores.get(id); return { riskScored: score != null, risk: score?.risk ?? 0, trust: score?.trust ?? null, riskFactors: score?.risk_factors ?? [], trustFactors: score?.trust_factors ?? [], samples: score?.samples ?? 0 }; };
  const runsById = new Map(input.runs.map((run) => [run.id, run]));
  const jobsByRun = new Map<string, BackendJob[]>();
  for (const job of input.jobs) jobsByRun.set(job.run_id, [...(jobsByRun.get(job.run_id) ?? []), job]);
  const newestRun = input.runs[0];
  const jarvis: Agent = {
    id: "agent-jarvis", name: "Rori", type: "Orchestrator",
    status: newestRun && ["queued", "running", "waiting_provider", "cancel_requested"].includes(newestRun.status) ? "active" : "idle",
    ...scored("jarvis"),
    authority: "Bounded executive", mission: newestRun ? clipped(newestRun.message) : "No submitted run",
    task: newestRun ? newestRun.status.replaceAll("_", " ") : "Waiting for work", model: "Backend configured",
    cost: 0, owner: "Organization", environment: "Control plane", lastActive: newestRun ? elapsed(newestRun.updated_at ?? newestRun.created_at) : "—",
    version: "0.2", runtime: "Temporal / Go", publicKey: "Local bearer identity", attestation: "Not attested", runId: newestRun?.id,
  };
	const deviceAgents: Agent[] = input.devices.map((device) => {
		const latest = input.deviceJobs.find((job) => job.device_id === device.id && ["queued", "dispatched", "running", "cancel_requested"].includes(job.status));
		const online = device.status === "active" && hasFreshHeartbeat(device.last_seen_at, Date.now());
		return {
			id: device.id, name: device.name, type: "Device Worker", status: device.status === "pending" ? "idle" : device.status === "suspended" || device.status === "revoked" ? "suspended" : online ? "active" : "offline",
			...scored(`device:${device.id}`),
			authority: `${device.capabilities.length} capabilities`, mission: latest ? latest.action : "Device execution", task: latest ? latest.status : online ? "Waiting for work" : "Worker offline",
			model: "No model", cost: 0, owner: "Organization", environment: device.hostname, lastActive: device.last_seen_at ? elapsed(device.last_seen_at) : "Never",
			version: device.version, runtime: device.platform, publicKey: device.key_fingerprint,
			attestation: device.status === "pending" ? "Pending verification" : device.status === "revoked" ? "Revoked" : device.status === "suspended" ? "Suspended" : "Not attested",
		} satisfies Agent;
	});
	const agents: Agent[] = [jarvis, ...deviceAgents, ...input.jobs.map((job) => {
    const run = runsById.get(job.run_id);
    const role = job.assigned_role;
    const failed = job.status === "failed";
    return {
      id: job.id, name: `${role[0].toUpperCase()}${role.slice(1)} Agent`, type: role === "critic" ? "Verifier" : "Specialist",
      status: job.status === "running" || job.status === "queued" || job.status === "waiting" ? "active" : failed ? "failed" : "idle",
      ...scored(role),
      authority: "Run scoped", mission: run ? clipped(run.message) : job.run_id, task: clipped(job.objective), model: "Run snapshot",
      cost: 0, owner: "Organization", environment: "Temporal worker", lastActive: elapsed(job.updated_at), version: "0.2",
      runtime: "Temporal activity", publicKey: `job:${job.ref || job.id.slice(0, 8)}`,
      attestation: "Not attested", runId: job.run_id,
    } satisfies Agent;
  })];
  const missions: Mission[] = input.runs.map((run) => {
    const jobs = jobsByRun.get(run.id) ?? [];
    const done = jobs.filter((job) => ["completed", "failed", "canceled"].includes(job.status)).length;
    const completion = run.status === "completed" ? 100 : run.status === "failed" || run.status === "canceled" ? Math.max(10, Math.round((done / Math.max(1, jobs.length)) * 100)) : Math.min(95, Math.round((done / Math.max(1, jobs.length || 1)) * 100));
    return {
      id: run.id, name: clipped(run.message, 90), status: run.status, owner: "Organization", coordinator: "Rori", agents: jobs.length + 1, failedJobs: jobs.filter((job) => job.status === "failed").length,
      completion, risk: run.status === "failed" ? 78 : run.status === "cancel_requested" ? 55 : run.status === "canceled" ? 42 : 20,
      tokens: "checkpointed", runtime: elapsed(run.created_at),
      sessionId: run.session_id, answer: run.answer, error: run.error, createdAt: run.created_at,
      model: run.model, roleModels: run.role_models, complexity: run.complexity, complexityScore: run.complexity_score, reasoningEffort: run.reasoning_effort,
    };
  });
  const activities: ActivityEvent[] = input.events.slice(0, 100).map((event) => ({
    id: String(event.id), time: new Date(event.created_at).toISOString().slice(11, 19), agent: event.actor === "worker" ? "Rori Worker" : event.actor,
    action: event.type, resource: event.record_id, policy: event.outcome, risk: eventRisk(event), mission: event.run_id ?? "system", severity: severity(event.outcome),
  }));
  const certificates: DecisionCertificate[] = input.decisions.map((decision) => ({
    id: decision.ref || decision.id, recordId: decision.id, status: decision.status,
    agent: decision.run_id ? "Rori" : "Operator", mission: decision.project_id ?? decision.run_id ?? "Unscoped",
    action: decision.recommendation, confidence: null,
    risk: decision.status === "rejected" ? 66 : decision.status === "proposed" ? 34 : 18,
    blastRadius: "Advisory record", policy: "Explicit owner authority", approval: decision.status,
    result: decision.title, hash: `sha256:${createHash("sha256").update(JSON.stringify(decision)).digest("hex").slice(0, 16)}…`,
    timestamp: decision.accepted_at ?? decision.created_at,
  }));
  const approvals = input.approvals.filter((approval) => approval.status === "pending").map((approval) => ({
		id: approval.ref || approval.id, recordId: approval.id, agent: approval.requested_by, mission: approval.resource_type === "external_action" ? "External action" : "Device control",
		action: approval.action, reason: approval.justification, target: `${approval.resource_type}:${approval.resource_id}`,
		risk: approval.risk_score, blastRadius: approval.blast_radius, sensitivity: approval.resource_type === "external_action" ? "Outside system" : "Local workspace",
		impact: approval.resource_type === "external_action" ? "Sends this exact request to the outside system once after approval" : "Starts a durable device job after approval", reversible: false, confidence: null, evidence: 1,
		status: "pending" as const, policy: approval.policy, proposalHash: approval.proposal_hash,
		projectId: typeof approval.proposal.project_id === "string" ? approval.proposal.project_id : undefined,
    proposal: approval.proposal,
	}));
  return {
    backendStatus: "healthy", fetchedAt: new Date().toISOString(), agents, missions, activities, approvals, certificates,
    devices: input.devices, deviceJobs: input.deviceJobs,
    records: {
      projects: input.projects ?? [], objectives: input.objectives ?? [],
      sessions: input.sessions ?? [], runs: input.runs, jobs: input.jobs, results: input.results ?? [], evidence: input.evidence ?? [],
      artifacts: input.artifacts ?? [], decisions: input.decisions, events: input.events, deviceReceipts: input.deviceReceipts ?? [],
    },
    totals: input.totals,
  };
}
