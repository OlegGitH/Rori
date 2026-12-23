import type { LucideIcon } from "lucide-react";
import { Bell, BookOpen, Boxes, Building2, CloudCog, Code2, KeyRound, Laptop, Network, Rocket, Route, ShieldAlert, ShieldCheck, TestTube2, Workflow } from "lucide-react";

export type DocumentationCategory = "Start here" | "Operate" | "Security" | "Extend";

export interface DocumentationEntry {
  slug: string;
  title: string;
  shortTitle: string;
  summary: string;
  category: DocumentationCategory;
  audience: string;
  icon: LucideIcon;
  tags: string[];
}

export const documentationEntries: DocumentationEntry[] = [
  { slug: "getting-started", title: "Getting started", shortTitle: "Getting started", summary: "Install Rori, add one provider key, run a first mission, then connect a computer and approve a command.", category: "Start here", audience: "Everyone", icon: Rocket, tags: ["setup", "install", "quick start", "provider key", "first mission"] },
  { slug: "overview", title: "Rori documentation", shortTitle: "Documentation home", summary: "Find the right guide, and see what the status labels in the console mean.", category: "Start here", audience: "Everyone", icon: BookOpen, tags: ["introduction", "status", "guide"] },
  { slug: "web-console", title: "Web console", shortTitle: "Web console", summary: "Plan work, launch and follow runs, decide approvals, use the phone view and read the numbers correctly.", category: "Start here", audience: "Operators", icon: Network, tags: ["runs", "approvals", "queues", "mobile", "phone", "history", "scores"] },
  { slug: "model-providers", title: "Model providers and budgets", shortTitle: "Models & budgets", summary: "Add and test provider keys, choose which model each role uses, and cap what a run, day or month may cost.", category: "Start here", audience: "Operators and administrators", icon: KeyRound, tags: ["api keys", "models", "routes", "tokens", "cost", "budget", "APINex"] },
  { slug: "computer-agents", title: "Computer agents", shortTitle: "Computer agents", summary: "Connect a macOS, Linux or Windows computer, grant capabilities, and suspend or remove it.", category: "Operate", audience: "Administrators", icon: Laptop, tags: ["macos", "linux", "windows", "provisioning", "command.run"] },
  { slug: "alien-agents", title: "Alien agents", shortTitle: "Alien agents", summary: "Give Codex, Claude Code, Gemini CLI or another assistant a scoped task, then review what it hands back.", category: "Operate", audience: "Operators and assistant users", icon: Workflow, tags: ["alien", "codex", "claude", "gemini", "handoff", "session workers"] },
  { slug: "notifications", title: "Project notifications", shortTitle: "Notifications", summary: "Send a project's events to email, Telegram, a signed webhook or an API call.", category: "Operate", audience: "Administrators and operators", icon: Bell, tags: ["email", "telegram", "webhook", "api", "alerts", "smtp"] },
  { slug: "tenancy", title: "Tenants, roles and shared projects", shortTitle: "Tenants", summary: "Create, limit and suspend organizations, assign roles and share projects read-only.", category: "Operate", audience: "Platform and organization administrators", icon: Building2, tags: ["tenants", "organizations", "roles", "admin", "sharing", "limits"] },
  { slug: "operator-guide", title: "Operator guide", shortTitle: "Operator guide", summary: "Configure, start, diagnose, back up, restore and upgrade a Rori installation.", category: "Operate", audience: "Operators and administrators", icon: CloudCog, tags: ["configuration", "backup", "restore", "upgrade", "remote access", "troubleshooting"] },
  { slug: "security-and-authority", title: "Security and authority", shortTitle: "Security model", summary: "Understand identities, the credential vault, exact approvals, runtime protections and current limits.", category: "Security", audience: "Administrators and security teams", icon: ShieldCheck, tags: ["auth", "roles", "vault", "approvals", "egress"] },
  { slug: "threat-model", title: "Threat model", shortTitle: "Threat model", summary: "What Rori protects, who might attack it, which controls answer each threat, and what is worth testing.", category: "Security", audience: "Security reviewers", icon: ShieldAlert, tags: ["threats", "trust boundaries", "controls", "review"] },
  { slug: "architecture", title: "Architecture", shortTitle: "Architecture", summary: "See the components, trust boundaries, records and code layout, and the limits of the design.", category: "Extend", audience: "Engineers", icon: Boxes, tags: ["components", "temporal", "postgresql", "deployment", "trust boundaries"] },
  { slug: "execution-and-recovery", title: "Execution and recovery", shortTitle: "Durable execution", summary: "Follow a request through submission, Temporal execution, checkpoints, retries, cancellation and recovery.", category: "Extend", audience: "Engineers", icon: Route, tags: ["temporal", "retries", "checkpoints", "outbox"] },
  { slug: "api-and-clients", title: "API and clients", shortTitle: "API reference", summary: "Use the authenticated HTTP API, the terminal client and the signed device protocol.", category: "Extend", audience: "Developers", icon: Code2, tags: ["http", "cli", "routes", "authentication"] },
  { slug: "testing", title: "Testing", shortTitle: "Testing", summary: "Run the unit, integration, browser and recovery tests.", category: "Extend", audience: "Contributors", icon: TestTube2, tags: ["tests", "coverage", "e2e"] },
];

export const documentationCategories: DocumentationCategory[] = ["Start here", "Operate", "Security", "Extend"];

export function documentationEntry(slug: string) {
  return documentationEntries.find((entry) => entry.slug === slug);
}
