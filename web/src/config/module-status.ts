export type ModuleStatus = "operational" | "derived" | "demonstration" | "planned";

export interface ModuleStatusRecord {
  path: string;
  status: ModuleStatus;
  source: string;
  enforcement: string;
  phase: string;
  limitations?: string;
}

const operational = (path: string, source: string, enforcement: string, phase = "Current"):
  ModuleStatusRecord => ({ path, status: "operational", source, enforcement, phase });
const derived = (path: string, source: string, enforcement: string, phase = "Current"):
  ModuleStatusRecord => ({ path, status: "derived", source, enforcement, phase });
const planned = (path: string, phase: string): ModuleStatusRecord => ({
  path,
  status: "planned",
  source: "No operational data source",
  enforcement: "No enforcement API",
  phase,
});

/**
 * Product-truth registry for every visible console route. Page chrome,
 * navigation, documentation and tests consume this list so a demonstration
 * signal cannot acquire an operational label inside an individual component.
 */
const limitations: Record<string, string> = {
  dashboard: "Budget limits are configured caps, not provider balances. Costs are recorded estimates. No data or no findings is not proof of safety.",
  agents: "Risk and trust are rule-based indices from grants and loaded outcomes, not calibrated probabilities or security attestations.",
  "agents/[agentId]": "Identity registration is not runtime attestation. Risk and trust are heuristic; sample counts and factors limit their interpretation.",
  evidence: "Supplied material is not independently verified; model-authored knowledge remains unverified. Linking evidence to a decision does not verify the claim, and contradiction detection is not built.",
  decisions: "Acceptance records human adoption, not factual verification. These records are not signed decision certificates.",
  provenance: "Links reconstruct saved record relationships, not the authenticity or independence of original sources.",
  security: "Rule-based findings cover saved records. No finding does not mean no threat; this is not a penetration test or complete security assessment.",
  cyberguard: "Native sign-in observations and enrolled exported-alert collectors are available. Coverage requires actual fresh deliveries. Shield restrictions require a separate gateway, human approval and independent verification; no OS isolation is claimed.",
  "security/memory": "Rule-based screening can miss attacks. A clean interception is not proof that context is safe.",
  "security/supply-chain": "Advisory matching is limited to known inventory and reported versions; it does not establish exploitability or a clean supply chain.",
  activity: "Risk numbers are display heuristics from event outcomes, not measured attack likelihood. Only recorded activity is visible.",
  missions: "Completion reflects saved job states; run risk is a status-based display heuristic, not an assessed probability. The success rate counts finished runs only; small samples do not predict future success.",
  swarm: "Rule matches flag patterns for review; they do not prove coordination, malicious intent or compromise.",
  audit: "Database events are append-only for application credentials, but are not a signed tamper-proof hash chain. Device receipts have separate signatures.",
  replay: "Saved-record reconstruction is not deterministic model replay. Simulations do not prove what a live action would do.",
  costs: "The monthly $300 default is a saved spending cap, not prepaid credit or a provider balance. Costs are recorded estimates and reservations, not invoices.",
  models: "Catalog capability, price and connection observations can become stale; availability does not guarantee credit, quota or task success.",
  "settings/vault": "A passed test describes that saved request only, not current credit or future access. Keys remain server-side.",
};

export const moduleStatusRegistry: Record<string, ModuleStatusRecord> = Object.fromEntries([
 operational("execution-queues","PostgreSQL execution policies, ordered task selections, run checkpoints and usage","Atomic admission controls; native Temporal execution; existing budgets and approvals"),
 operational("notifications","Committed audit events, per-user read receipts and notification preferences","Authenticated organization/user scope; in-app polling; no external delivery"),
  operational("mobile", "Authenticated project, task, run, usage, approval and device records", "Existing role/scoped APIs; confirmed mutations; online-only controls; home-screen manifest"),
  derived("dashboard", "Organization-scoped control-plane snapshot, model attempts, budgets and Alien worker observations", "Read-only derived view; optional browser usage widget, no account-quota inference"),
  derived("portfolio", "Project, objective, run, work and usage records", "Read-only derived view"),
  derived("project-overview", "Organization-scoped projects, saved deployment state and objectives", "Read-only image gallery; recorded status, not an uptime probe"),
  operational("projects", "PostgreSQL projects and objectives", "Project and objective APIs"),
  operational("alien-agents", "Scoped external assistants, versioned project context, checkpoints, successor handovers and reviewed handoffs", "Guest-token protocol; supervised local CLI workers; administrator-configured cross-provider fallback; original task budgets; account/workspace leases; administrator mode grants; durable context; human handoff acceptance"),
  operational("project-scans", "Configured project watchers and durable scan reports", "Organization-scoped read-only scanner; administrator configuration"),
  operational("projects/[projectId]", "Project-linked durable records", "Project, work, mission and decision APIs"),
  operational("work", "PostgreSQL work items", "Work-item and run submission APIs"),
  operational("missions", "PostgreSQL runs and Temporal workflows", "Session, run and cancellation APIs"),
  derived("agents", "Run, specialist-job and device identities", "Read-only derived view"),
  derived("agents/[agentId]", "Run, job, result, evidence, event and device records", "Supported actions link to their owning APIs"),
  operational("devices", "Signed device enrollment, job and receipt records", "Device protocol and administration APIs"),
  derived("topology", "Service probes, recent workflow/activity polling, saved provider observations, device heartbeats and MCP records", "Read-only observations; freshness does not establish execution capacity, credit or tool authority"),

  derived("authority", "Run template, autonomy settings, tool policies, and device grants", "Resolved view; changes go through Autonomy and Tool Registry"),
  derived("delegation", "Run, job, tool-output, device-job, and approval records", "Read-only derived view"),
  operational("approvals", "PostgreSQL approval proposals", "Authenticated approve and deny APIs"),
  operational("autonomy", "Organization settings", "Settings API; frozen into each new run"),

  operational("evidence", "PostgreSQL evidence and lineage records", "Evidence read APIs"),
  operational("decisions", "PostgreSQL proposed and adopted decisions", "Proposal, accept, reject and supersede APIs"),
  derived("provenance", "Evidence, result, job, run and decision lineage", "Read-only derived view"),
  operational("agent-court", "Critic reviews and human rulings", "Ruling API; overturned scores feed the model steward"),

  operational("security", "Sentinel findings, incidents, and quarantines", "Scan API; sentinel runs every five minutes"),
  operational("cyberguard", "Refused authentications, token origins, honeytokens, enrolled assets, ATT&CK coverage and threat hypotheses", "Asset-bound collection, frozen Investigator evidence, reviewed patterns and hypotheses, scoped human approvals and signed gateway receipts; optional integrations require operator setup"),
  operational("security/threats", "Sentinel findings from saved records", "Finding triage and incident APIs"),
  operational("security/incidents", "Incidents, linked findings, quarantines, and audit timeline", "Incident and quarantine APIs"),
  operational("security/quarantine", "Quarantine records with saved prior state", "Enforced on devices, models, tools, MCP servers, runs, and tokens"),
  operational("security/memory", "Firewall mode and interception findings", "Applied to every tool result before it reaches a model"),
  derived("security/tools", "Tool catalog, grants, usage, findings, and policies", "Policies are enforced through the Tool Registry"),
  operational("security/supply-chain", "Compiled module inventory, OSV.dev advisories, and device agent versions", "Advisory scan API"),

  operational("records", "Organization-scoped saved records, cursor-paged without a total-record cap", "Read-only fixed collection API; active principal and RLS; search and project filters"),
  operational("activity", "Append-only PostgreSQL events", "Event read API"),
  derived("traces", "Ordered durable run events", "Read-only reconstruction"),
  derived("replay", "Saved input, jobs, events, artifacts and results", "Read-only reconstruction"),
  derived("audit", "Append-only events and signed device receipts", "Audit and receipt read APIs"),

  derived("social-graph", "Jobs, reviews, continuations, device jobs, and decisions", "Read-only derived view"),
  derived("swarm", "Sentinel swarm rules over runs, jobs, tool calls, and attempts", "Findings feed incidents and quarantine"),
  derived("icn", "Delegation, provider, device, heartbeat, outbox, and webhook records; Temporal pollers", "Read-only observations; freshness does not establish execution capacity, credit or tool authority"),

  operational("tools", "Runtime tool catalog and tool policies", "Policy API; disabled tools are removed from new runs"),
  operational("mcp", "Registered MCP servers and discovered tool contracts", "Discovery, pinning, and drift detection; agents do not call MCP tools"),
  operational("models", "Model profiles, steward outcomes, versioned APINex specialist rules, and advisory API selection", "Model mode, price, authenticated APINex routing rules, and steward refresh APIs"),
  operational("data", "Per-category record inventory", "Administrator JSON-lines export"),
  operational("network-access", "Egress allowlist and destinations in use", "Enforced at the HTTP transport on every organization workload request, including redirects"),
  operational("costs", "Saved provider attempt usage, historical costs, in-flight reservations and in-app budget notices", "Run, daily, monthly, and provider budget APIs"),

  operational("chaos", "Time-boxed fault drills and their observed effects", "Faults injected into live model routing; auto-expire"),
  derived("digital-twin", "Mirror of routing policy, model health, budgets, settings, and network rules", "Read-only invariant checks"),
  operational("red-team", "Adversarial campaigns run as budget-capped real runs", "Verdicts judged from recorded behavior"),
  derived("simulations", "Model profiles, outcomes, prices, and measured calls per run", "What-if replanning; nothing live changes"),

  operational("docs", "Versioned repository documentation", "Read-only documentation"),
  operational("docs/[slug]", "Versioned repository documentation", "Read-only documentation"),
  derived("architecture", "Versioned diagrams and live backend health", "Read-only architecture view"),
  operational("integrations", "Provider, identity, Temporal, Redis, MCP, and webhook connections", "Signed webhook delivery with retries"),
  operational("platform-admin", "Organizations, platform administrators and project grants", "Platform-administrator-only APIs; tenant isolation unchanged; limits enforced on user and project creation; sharing is a read-only projection"),
  operational("shared-projects", "Projects other organizations shared with this one", "Read-only projection of title, status and links; no tasks, repository, logs or customer data"),
  operational("users", "Organization memberships and tokens", "Organization-local membership and token APIs; last active local admin protection; separate authoritative IdP revocation"),
  operational("settings/vault", "Encrypted provider credential metadata, saved test observations and advisory API guidance", "Explicit credential create, test, rotate and revoke APIs; rotation clears cached connection results"),
  operational("settings", "Organization settings and versioned working rules", "Administrator settings API; rules are frozen agent guidance, not an automatic deployment executor"),
].map((record) => [record.path, { ...record, limitations: limitations[record.path] }]));

export function normalizeModulePath(pathname: string) {
  const path = pathname.replace(/^\/+|\/+$/g, "");
  if (/^mobile\/(overview|projects|work|approvals|devices)$/.test(path)) return "mobile";
  if (/^agents\/[^/]+$/.test(path)) return "agents/[agentId]";
  if (/^projects\/[^/]+$/.test(path)) return "projects/[projectId]";
  if (/^docs\/[^/]+$/.test(path)) return "docs/[slug]";
  return path;
}

export function moduleStatusForPath(pathname: string): ModuleStatusRecord {
  const normalized = normalizeModulePath(pathname);
  return moduleStatusRegistry[normalized] ?? planned(normalized, "Unscheduled");
}

/** Collections whose complete history the record browser can page through. */
const historyCollections: Record<string, string> = {
  dashboard: "runs", portfolio: "projects", projects: "projects", "project-overview": "projects", "projects/[projectId]": "work_items",
  work: "work_items", missions: "runs", agents: "jobs", evidence: "evidence", decisions: "decisions", provenance: "evidence",
  activity: "events", audit: "events", devices: "devices", traces: "events", replay: "events",
};

/** Link to the full saved history behind a page that shows only recent records. */
export function historyHrefForPath(pathname: string) {
  const record = moduleStatusForPath(pathname);
  const collection = historyCollections[record.path];
  if (!collection) return null;
  const params = new URLSearchParams({ resource: collection });
  if (record.path === "projects/[projectId]") params.set("project_id", pathname.split("/").filter(Boolean)[1]);
  return `/records?${params}`;
}
