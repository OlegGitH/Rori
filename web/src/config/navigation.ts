import type { LucideIcon } from "lucide-react";
import { Bell, BookOpen, Bot, BrainCircuit, ClipboardCheck, Crosshair, FlaskConical, FolderKanban, History, Inbox, Laptop, LayoutDashboard, Orbit, ScanSearch, Scale, Settings, Shield, Users, Waypoints, Wrench } from "lucide-react";

/** Who may see a page beyond any signed-in member. */
export type NavAccess = "admin" | "platform";
export interface NavTab { href: string; label: string; access?: NavAccess }
export interface NavItem { href: string; label: string; icon: LucideIcon; tabs?: NavTab[] }
export interface NavGroup { label: string; items: NavItem[] }

/**
 * The sidebar lists one entry per area; related pages are tabs inside it.
 * Every tab keeps its own URL, so links and bookmarks to it keep working.
 */
export const navigation: NavGroup[] = [
  { label: "Work", items: [
    { href: "/dashboard", label: "Home", icon: LayoutDashboard },
    { href: "/projects", label: "Projects", icon: FolderKanban, tabs: [
      { href: "/projects", label: "Projects" },
      { href: "/project-overview", label: "Gallery" },
      { href: "/portfolio", label: "Portfolio" },
      { href: "/shared-projects", label: "Shared with us" },
    ] },
    { href: "/work", label: "Work inbox", icon: Inbox },
    { href: "/missions", label: "Runs", icon: Orbit, tabs: [
      { href: "/missions", label: "Missions" },
      { href: "/execution-queues", label: "Execution queues" },
    ] },
    { href: "/approvals", label: "Approvals", icon: ClipboardCheck },
    { href: "/notifications", label: "Notifications", icon: Bell, tabs: [
      { href: "/notifications", label: "Notifications" },
      { href: "/activity", label: "Event timeline" },
    ] },
  ] },
  { label: "Agents", items: [
    { href: "/agents", label: "Agents", icon: Bot, tabs: [
      { href: "/agents", label: "Fleet" },
      { href: "/delegation", label: "Delegation" },
      { href: "/social-graph", label: "Interactions" },
      { href: "/authority", label: "Authority" },
    ] },
    { href: "/alien-agents", label: "Alien Agents", icon: Users },
    { href: "/devices", label: "Computers", icon: Laptop },
    { href: "/project-scans", label: "Project scans", icon: ScanSearch },
  ] },
  { label: "Trust & security", items: [
    { href: "/security", label: "Security", icon: Shield, tabs: [
      { href: "/security", label: "Overview" },
      { href: "/security/threats", label: "Threats" },
      { href: "/security/incidents", label: "Incidents" },
      { href: "/security/quarantine", label: "Quarantine" },
      { href: "/security/memory", label: "Memory firewall" },
      { href: "/security/tools", label: "Tool security" },
      { href: "/security/supply-chain", label: "Supply chain" },
      { href: "/swarm", label: "Swarm" },
    ] },
    { href: "/cyberguard", label: "CyberGuard", icon: Crosshair },
    { href: "/decisions", label: "Evidence & decisions", icon: Scale, tabs: [
      { href: "/decisions", label: "Decisions" },
      { href: "/evidence", label: "Evidence" },
      { href: "/provenance", label: "Provenance" },
      { href: "/agent-court", label: "Agent Court" },
    ] },
    { href: "/chaos", label: "Resilience lab", icon: FlaskConical, tabs: [
      { href: "/chaos", label: "Chaos drills" },
      { href: "/red-team", label: "Red team" },
      { href: "/digital-twin", label: "Digital twin" },
      { href: "/simulations", label: "Simulations" },
    ] },
  ] },
  { label: "Observe", items: [
    { href: "/records", label: "History", icon: History, tabs: [
      { href: "/records", label: "Records" },
      { href: "/traces", label: "Traces" },
      { href: "/replay", label: "Replay" },
      { href: "/audit", label: "Audit" },
    ] },
    { href: "/topology", label: "System map", icon: Waypoints, tabs: [
      { href: "/topology", label: "Topology" },
      { href: "/icn", label: "ICN fabric" },
    ] },
  ] },
  { label: "Settings", items: [
    { href: "/models", label: "Models & costs", icon: BrainCircuit, tabs: [
      { href: "/models", label: "Models" },
      { href: "/costs", label: "Costs & budgets" },
    ] },
    { href: "/tools", label: "Tools & network", icon: Wrench, tabs: [
      { href: "/tools", label: "Tool registry" },
      { href: "/mcp", label: "MCP servers" },
      { href: "/network-access", label: "Network access" },
    ] },
    { href: "/settings", label: "Settings", icon: Settings, tabs: [
      { href: "/settings", label: "General" },
      { href: "/autonomy", label: "Autonomy" },
      { href: "/users", label: "Users", access: "admin" },
      { href: "/settings/vault", label: "Credential vault", access: "admin" },
      { href: "/integrations", label: "Integrations" },
      { href: "/data", label: "Data" },
      { href: "/platform-admin", label: "Tenants", access: "platform" },
    ] },
    { href: "/docs", label: "Docs", icon: BookOpen, tabs: [
      { href: "/docs", label: "Documentation" },
      { href: "/architecture", label: "Architecture" },
    ] },
  ] },
];

/** Pages folded into others; old links land on the page that now holds the content. */
export const retiredRoutes: Record<string, string> = {
  passports: "/agents",
  reputation: "/missions",
  policies: "/approvals",
  epistemic: "/evidence",
  network: "/topology",
};

/** Where a retired path now lives. Own keys only: "constructor" or "toString" are not routes. */
export function retiredRoute(path: string): string | undefined {
  return Object.hasOwn(retiredRoutes, path) ? retiredRoutes[path] : undefined;
}

export interface Viewer { role?: string; platform?: boolean }

export function canSee(access: NavAccess | undefined, viewer: Viewer | null) {
  if (!access) return true;
  if (!viewer) return false;
  return access === "platform" ? viewer.platform === true : viewer.role === "admin";
}

const matches = (pathname: string, href: string) => pathname === href || pathname.startsWith(`${href}/`);

/** Every page reachable from the sidebar, with the area it belongs to. */
export const allNavPages = navigation.flatMap((group) => group.items.flatMap((item) =>
  (item.tabs ?? [{ href: item.href, label: item.label }]).map((tab) => ({ ...tab, area: item.label, group: group.label }))));

/** The sidebar entry and tab for a path; detail pages (`/agents/a1`) belong to their list. */
export function locate(pathname: string) {
  const page = allNavPages.filter((candidate) => matches(pathname, candidate.href)).sort((a, b) => b.href.length - a.href.length)[0];
  if (!page) return null;
  const item = navigation.flatMap((group) => group.items).find((entry) => entry.label === page.area)!;
  return { item, tab: page };
}
