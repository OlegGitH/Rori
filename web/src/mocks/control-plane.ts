import type { ActivityEvent, Agent, Approval, DecisionCertificate, Mission, ToolRecord } from "@/types/control-plane";

export const agents: Agent[] = [
  { id: "agt-jarvis-01", name: "Rori", type: "Orchestrator", status: "active", risk: 18, trust: 96, authority: "Privileged", mission: "Competitive Analysis", task: "Synthesizing findings", model: "GPT-6", cost: 84.21, owner: "Owner", environment: "Production", lastActive: "now", version: "4.7.2", runtime: "Temporal / Go", publicKey: "ed25519:9f3a…e81c", attestation: "Verified" },
  { id: "agt-research-07", name: "Research Agent", type: "Specialist", status: "active", risk: 24, trust: 91, authority: "Bounded", mission: "Competitive Analysis", task: "Validating market claims", model: "GPT-5.4", cost: 42.80, owner: "Strategy", environment: "Production", lastActive: "12s", version: "2.4.1", runtime: "Container / Python", publicKey: "ed25519:bb8e…210a", attestation: "Verified" },
  { id: "agt-code-12", name: "Coding Agent", type: "Engineering", status: "active", risk: 42, trust: 87, authority: "Sandboxed", mission: "API Reliability", task: "Running integration tests", model: "Codex-6", cost: 67.14, owner: "Platform", environment: "Staging", lastActive: "4s", version: "3.1.0", runtime: "Firecracker", publicKey: "ed25519:2d5f…6a01", attestation: "Verified" },
  { id: "agt-sec-03", name: "Security Agent", type: "Security", status: "active", risk: 9, trust: 98, authority: "Monitor", mission: "Continuous Defense", task: "Evaluating anomalous delegation", model: "GPT-5.4", cost: 31.02, owner: "Security", environment: "Production", lastActive: "now", version: "5.0.3", runtime: "WASM", publicKey: "ed25519:61d0…c773", attestation: "Verified" },
  { id: "agt-fin-02", name: "Finance Agent", type: "Finance", status: "suspended", risk: 88, trust: 41, authority: "Revoked", mission: "—", task: "Blocked wire transfer", model: "GPT-5.2", cost: 12.95, owner: "Finance", environment: "Production", lastActive: "8m", version: "1.9.8", runtime: "Container / Node", publicKey: "ed25519:f813…ab10", attestation: "Suspended" },
  { id: "agt-verify-04", name: "Verification Agent", type: "Verifier", status: "idle", risk: 6, trust: 94, authority: "Read only", mission: "Competitive Analysis", task: "Awaiting evidence", model: "GPT-5.4", cost: 18.44, owner: "Risk", environment: "Production", lastActive: "3m", version: "2.2.0", runtime: "WASM", publicKey: "ed25519:018c…ee31", attestation: "Verified" },
];

export const missions: Mission[] = [
  { id: "msn-2841", name: "Market Research & Competitive Analysis", status: "running", owner: "Owner", coordinator: "Rori", agents: 5, completion: 68, risk: 38, tokens: "4.7M", runtime: "1h 24m" },
  { id: "msn-2839", name: "API Reliability Remediation", status: "review", owner: "Platform", coordinator: "Coding Agent", agents: 3, completion: 91, risk: 46, tokens: "2.1M", runtime: "48m" },
  { id: "msn-2834", name: "Quarterly Access Review", status: "running", owner: "Security", coordinator: "Security Agent", agents: 4, completion: 43, risk: 21, tokens: "890K", runtime: "2h 11m" },
];

export const activities: ActivityEvent[] = [
  { id: "evt-9105", time: "12:31:12", agent: "Research Agent", action: "web.search", resource: "external internet", policy: "allowed", risk: 12, mission: "market-research", severity: "safe" },
  { id: "evt-9104", time: "12:31:08", agent: "Coding Agent", action: "sandbox.execute", resource: "test-runner-04", policy: "allowed / isolated", risk: 34, mission: "api-reliability", severity: "info" },
  { id: "evt-9103", time: "12:30:57", agent: "Rori", action: "agent.delegate", resource: "Research Agent", policy: "depth 1 / allowed", risk: 18, mission: "market-research", severity: "info" },
  { id: "evt-9102", time: "12:30:44", agent: "Finance Agent", action: "payments.transfer", resource: "treasury-api", policy: "BLOCKED", risk: 94, mission: "unscoped", severity: "critical" },
  { id: "evt-9101", time: "12:30:43", agent: "Security Agent", action: "anomaly.detected", resource: "Finance Agent", policy: "containment triggered", risk: 88, mission: "continuous-defense", severity: "elevated" },
];

export const approvals: Approval[] = [
  { id: "apr-1048", agent: "Coding Agent", mission: "API Reliability", action: "Deploy patch to staging", reason: "Validate timeout fix under production-like traffic", target: "staging/api-gateway", risk: 46, blastRadius: "One staging cluster", sensitivity: "Internal", impact: "Rolling restart", reversible: true, confidence: 91, evidence: 8, status: "pending" },
  { id: "apr-1047", agent: "Research Agent", mission: "Competitive Analysis", action: "Access restricted report", reason: "Corroborate pricing claim", target: "data-room/vendor-report", risk: 31, blastRadius: "Single document", sensitivity: "Confidential", impact: "Read only", reversible: true, confidence: 78, evidence: 4, status: "pending" },
  { id: "apr-1046", agent: "Operations Agent", mission: "Vendor Migration", action: "Update DNS record", reason: "Shift 10% canary traffic", target: "cloudflare/prod-zone", risk: 72, blastRadius: "10% customer traffic", sensitivity: "Operational", impact: "External routing change", reversible: true, confidence: 84, evidence: 12, status: "pending" },
];

export const tools: ToolRecord[] = [
  { id: "tool-web", name: "web.search", provider: "Search Gateway", protocol: "MCP", capability: "External read", risk: 22, permissions: "Domain allowlist", agents: 7, calls: "18.4K", failures: 12, version: "2.8.1", trust: 96 },
  { id: "tool-git", name: "github.read", provider: "GitHub", protocol: "REST", capability: "Repository read", risk: 28, permissions: "Selected repos", agents: 4, calls: "6.2K", failures: 8, version: "1.14.0", trust: 98 },
  { id: "tool-exec", name: "sandbox.execute", provider: "Firecracker", protocol: "Native", capability: "Code execution", risk: 68, permissions: "Ephemeral VM", agents: 2, calls: "1.9K", failures: 31, version: "4.2.3", trust: 91 },
  { id: "tool-pay", name: "payments.transfer", provider: "Treasury", protocol: "REST", capability: "Financial write", risk: 96, permissions: "Human approval", agents: 1, calls: "14", failures: 2, version: "1.2.0", trust: 72 },
];

export const certificates: DecisionCertificate[] = [
  { id: "DEC-2026-0914", agent: "Rori", mission: "Competitive Analysis", action: "Recommend vendor B", confidence: 89, risk: 24, blastRadius: "Advisory only", policy: "GOV-DEC-04 passed", approval: "Owner / accepted", result: "Recommendation recorded", hash: "sha256:8ac4…119e", timestamp: "2026-09-16 12:22:09Z" },
  { id: "DEC-2026-0913", agent: "Security Agent", mission: "Continuous Defense", action: "Suspend Finance Agent", confidence: 97, risk: 88, blastRadius: "One agent identity", policy: "SEC-CONTAIN-01 passed", approval: "Automatic containment", result: "Agent suspended", hash: "sha256:97bb…32d0", timestamp: "2026-09-16 12:30:44Z" },
];
