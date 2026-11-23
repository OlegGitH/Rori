import type { LucideIcon } from "lucide-react";
import { Building2, Share2, Crosshair, Layers, Bell,Activity, BadgeCheck, BookOpen, Bot, Boxes, BrainCircuit, Bug, CircleDollarSign, ClipboardCheck, CloudCog, CodeXml, Database, FileClock, Fingerprint, FlaskConical, FolderKanban, Gavel, GitBranch, Globe2, KeyRound, Laptop, LayoutDashboard, LockKeyhole, MemoryStick, Network, Orbit, PackageSearch, RadioTower, Scale, ScrollText, Settings, Shield, ShieldAlert, ShieldCheck, Siren, Smartphone, Split, TestTubeDiagonal, Users, Waypoints, Wrench } from "lucide-react";

export interface NavItem { href: string; label: string; icon: LucideIcon; section: string }
export interface NavGroup { label: string; icon: LucideIcon; items: NavItem[] }

export const navigation: NavGroup[] = [
  { label: "Control", icon: LayoutDashboard, items: [
    { href: "/mobile", label: "Mobile Control", icon: Smartphone, section: "Overview" },
    { href: "/project-overview", label: "Project Overview", icon: Boxes, section: "Overview" },
    { href: "/dashboard", label: "Command Center", icon: LayoutDashboard, section: "Overview" }, { href: "/portfolio", label: "Project Portfolio", icon: FolderKanban, section: "Overview" },
    { href: "/shared-projects", label: "Shared Projects", icon: Share2, section: "Overview" },
    { href: "/projects", label: "Manage Projects", icon: FolderKanban, section: "Projects & work" }, { href: "/work", label: "Work inbox", icon: ClipboardCheck, section: "Projects & work" }, { href: "/missions", label: "Missions", icon: Orbit, section: "Projects & work" },
    { href: "/execution-queues", label: "Execution Queues", icon: Layers, section: "Projects & work" },
    { href: "/project-scans", label: "Project Scans", icon: ShieldCheck, section: "Projects & work" },
    { href: "/alien-agents", label: "Alien Agents", icon: Users, section: "Fleet" },
    { href: "/agents", label: "Agent Fleet", icon: Bot, section: "Fleet" }, { href: "/devices", label: "Computer Agents", icon: Laptop, section: "Fleet" }, { href: "/topology", label: "Topology", icon: Waypoints, section: "Fleet" },
  ]},
  { label: "Governance", icon: ShieldCheck, items: [
    { href: "/authority", label: "Authority", icon: KeyRound, section: "Authority & policy" }, { href: "/delegation", label: "Delegation", icon: GitBranch, section: "Authority & policy" },
    { href: "/policies", label: "Policies", icon: ShieldCheck, section: "Authority & policy" }, { href: "/approvals", label: "Approvals", icon: ClipboardCheck, section: "Authority & policy" },
    { href: "/passports", label: "Passports", icon: Fingerprint, section: "Identity & limits" }, { href: "/autonomy", label: "Autonomy", icon: Scale, section: "Identity & limits" },
  ]},
  { label: "Trust & Evidence", icon: BrainCircuit, items: [
    { href: "/epistemic", label: "Epistemic Engine", icon: BrainCircuit, section: "Knowledge" }, { href: "/evidence", label: "Evidence", icon: BadgeCheck, section: "Knowledge" },
    { href: "/provenance", label: "Provenance", icon: Split, section: "Knowledge" }, { href: "/decisions", label: "Decisions", icon: ScrollText, section: "Decisions" },
    { href: "/agent-court", label: "Agent Court", icon: Gavel, section: "Decisions" },
  ]},
  { label: "Security", icon: ShieldAlert, items: [
    { href: "/security", label: "Security Center", icon: Shield, section: "Detection & response" }, { href: "/cyberguard", label: "CyberGuard", icon: Crosshair, section: "Detection & response" }, { href: "/security/threats", label: "Threats", icon: ShieldAlert, section: "Detection & response" },
    { href: "/security/incidents", label: "Incidents", icon: Siren, section: "Detection & response" }, { href: "/security/quarantine", label: "Quarantine", icon: LockKeyhole, section: "Detection & response" },
    { href: "/security/memory", label: "Memory Firewall", icon: MemoryStick, section: "Protection" }, { href: "/security/tools", label: "Tool Security", icon: PackageSearch, section: "Protection" },
    { href: "/security/supply-chain", label: "Supply Chain", icon: Boxes, section: "Protection" },
  ]},
  { label: "Observability", icon: Activity, items: [
    {href:"/notifications",label:"Notifications",icon:Bell,section:"Runtime"},
    {href:"/records",label:"Record History",icon:Database,section:"Runtime"},
    { href: "/activity", label: "Event Timeline", icon: Activity, section: "Runtime" }, { href: "/traces", label: "Traces", icon: RadioTower, section: "Runtime" },
    { href: "/replay", label: "Black Box Replay", icon: FileClock, section: "Runtime" }, { href: "/audit", label: "Audit Receipts", icon: ScrollText, section: "Assurance" },
    { href: "/reputation", label: "Reputation", icon: BadgeCheck, section: "Assurance" },
  ]},
  { label: "Coordination", icon: Network, items: [
    { href: "/network", label: "Agent Network", icon: Network, section: "Connections" }, { href: "/social-graph", label: "Social Graph", icon: Users, section: "Connections" },
    { href: "/swarm", label: "Swarm Detector", icon: Orbit, section: "Collective behavior" }, { href: "/icn", label: "ICN Fabric", icon: Globe2, section: "Collective behavior" },
  ]},
  { label: "Resources", icon: Boxes, items: [
    { href: "/tools", label: "Tool Registry", icon: Wrench, section: "AI & tools" }, { href: "/mcp", label: "MCP Security", icon: CodeXml, section: "AI & tools" },
    { href: "/models", label: "Models", icon: BrainCircuit, section: "AI & tools" }, { href: "/data", label: "Data", icon: Database, section: "Infrastructure" },
    { href: "/network-access", label: "Network Access", icon: Globe2, section: "Infrastructure" }, { href: "/costs", label: "Costs", icon: CircleDollarSign, section: "Infrastructure" },
  ]},
  { label: "Testing", icon: FlaskConical, items: [
    { href: "/chaos", label: "Chaos", icon: Bug, section: "Resilience" }, { href: "/digital-twin", label: "Digital Twin", icon: FlaskConical, section: "Resilience" },
    { href: "/red-team", label: "Red Team", icon: TestTubeDiagonal, section: "Adversarial" }, { href: "/simulations", label: "Simulations", icon: Orbit, section: "Adversarial" },
  ]},
  { label: "System", icon: Settings, items: [
    { href: "/docs", label: "Documentation", icon: BookOpen, section: "Guidance" },
    { href: "/architecture", label: "Architecture Atlas", icon: Boxes, section: "Guidance" },
    { href: "/integrations", label: "Integrations", icon: CloudCog, section: "Administration" }, { href: "/users", label: "Users", icon: Users, section: "Administration" },
    { href: "/platform-admin", label: "Tenants", icon: Building2, section: "Administration" },
    { href: "/settings/vault", label: "Credential Vault", icon: KeyRound, section: "Administration" }, { href: "/settings", label: "Settings", icon: Settings, section: "Administration" },
  ]},
];

export const allNavItems = navigation.flatMap((group) => group.items);
