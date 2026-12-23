import { hasFreshHeartbeat } from "@/lib/heartbeat";
import type { BackendProjectRecord, ControlPlaneSnapshot, ProjectType, Severity } from "@/types/control-plane";

const projectDashboards: Record<ProjectType, { title: string; description: string }> = {
  general: { title: "Project Command Center", description: "Missions, evidence, decisions, and execution health for this project." },
  software_delivery: { title: "Software Delivery — Command Center", description: "Delivery missions, specialist execution, failures, evidence, and release decisions." },
  research: { title: "Research — Evidence Command Center", description: "Research missions, evidence quality, verification work, and recorded conclusions." },
  security_operations: { title: "Security Operations — Command Center", description: "Security missions, failed actions, approvals, evidence, and containment posture." },
  operations: { title: "Operations — Command Center", description: "Operational missions, durable execution, computer workers, and recovery posture." },
};

const runningStatuses = new Set(["queued", "running", "cancel_requested"]);

export const formatTokens = (value: number) => value.toLocaleString("en-US");
export const formatCost = (value: number) => `$${value.toFixed(4)}`;

export function dashboardViewModel(snapshot: ControlPlaneSnapshot, selectedProject: BackendProjectRecord | null) {
  const scopedRuns = selectedProject ? snapshot.records.runs.filter((run) => run.project_id === selectedProject.id) : snapshot.records.runs;
  const runIDs = new Set(scopedRuns.map((run) => run.id));
  const scopedJobs = selectedProject ? snapshot.records.jobs.filter((job) => runIDs.has(job.run_id)) : snapshot.records.jobs;
  const jobIDs = new Set(scopedJobs.map((job) => job.id));
  const scopedResults = selectedProject ? snapshot.records.results.filter((result) => jobIDs.has(result.job_id)) : snapshot.records.results;
  const resultIDs = new Set(scopedResults.map((result) => result.id));
  const scopedEvidence = selectedProject ? snapshot.records.evidence.filter((item) => resultIDs.has(item.result_id)) : snapshot.records.evidence;
  const scopedDecisions = selectedProject ? snapshot.records.decisions.filter((item) => item.project_id === selectedProject.id) : snapshot.records.decisions;
  const scopedEvents = selectedProject ? snapshot.records.events.filter((event) => !!event.run_id && runIDs.has(event.run_id)) : snapshot.records.events;
  const scopedDeviceJobs = selectedProject ? snapshot.deviceJobs.filter((job) => job.project_id === selectedProject.id) : snapshot.deviceJobs;
  const deviceIDs = new Set(scopedDeviceJobs.map((job) => job.device_id));
  const scopedDevices = selectedProject ? snapshot.devices.filter((device) => deviceIDs.has(device.id)) : snapshot.devices;
  const agents = selectedProject ? snapshot.agents.filter((agent) => agent.id === "agent-jarvis" || (!!agent.runId && runIDs.has(agent.runId)) || deviceIDs.has(agent.id)) : snapshot.agents;
  const missions = selectedProject ? snapshot.missions.filter((mission) => runIDs.has(mission.id)) : snapshot.missions;
  const activities = selectedProject ? snapshot.activities.filter((event) => runIDs.has(event.mission)) : snapshot.activities;
  const approvals = selectedProject ? snapshot.approvals.filter((approval) => approval.projectId === selectedProject.id) : snapshot.approvals;
  const template = selectedProject ? projectDashboards[selectedProject.project_type] : null;
  const activeAgents = agents.filter((agent) => agent.status === "active").length;
  const runningMissions = missions.filter((mission) => runningStatuses.has(mission.status)).length;
  const completedMissions = missions.filter((mission) => mission.status === "completed").length;
  const pausedRuns = missions.filter((mission) => mission.status === "waiting_provider").length;
  const failedEvents = scopedEvents.filter((event) => event.outcome === "failed").length;
  const incidents = missions.filter((mission) => mission.status === "failed").length;
  const risk = agents.length ? Math.round(agents.reduce((sum, agent) => sum + agent.risk, 0) / agents.length) : 0;
  const suppliedEvidence = scopedEvidence.filter((item) => item.kind === "supplied").length;
  const unverifiedEvidence = scopedEvidence.filter((item) => item.kind === "unverified_model_knowledge").length;
  const scopedSessions = new Set(scopedRuns.map((run) => run.session_id)).size;
  const activeProjects = snapshot.records.projects.filter((project) => project.status === "active").length;
  const onlineDevices = scopedDevices.filter((device) => device.status === "active" && hasFreshHeartbeat(device.last_seen_at, Date.parse(snapshot.fetchedAt))).length;
  const posture = incidents || failedEvents ? "Attention required" : approvals.length ? "Awaiting authority" : "No failures in loaded records";
  const postureTone: Severity = incidents || failedEvents ? "critical" : approvals.length ? "warning" : "safe";
  const riskTone: Severity = risk >= 80 ? "critical" : risk >= 60 ? "elevated" : risk >= 35 ? "warning" : "safe";
  const artifactCount = selectedProject ? snapshot.records.artifacts.filter((item) => runIDs.has(item.run_id)).length : snapshot.records.artifacts.length;
  const projectUsage = snapshot.projectUsage ?? [];
  const portfolioTokens = projectUsage.reduce((sum, item) => sum + item.total_tokens, 0);
  const portfolioCost = projectUsage.reduce((sum, item) => sum + item.estimated_cost_usd, 0);

  return { scopedRuns, scopedJobs, scopedResults, scopedEvidence, scopedDecisions, scopedEvents, scopedDeviceJobs, scopedDevices, agents, missions, activities, approvals, template, activeAgents, runningMissions, pausedRuns, completedMissions, failedEvents, incidents, risk, suppliedEvidence, unverifiedEvidence, scopedSessions, activeProjects, onlineDevices, posture, postureTone, riskTone, artifactCount, projectUsage, portfolioTokens, portfolioCost };
}
