"use client";
import Link from "next/link";
import {NotificationBell} from "@/features/notifications/notification-bell";
import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState } from "react";
import { AlertOctagon, BookOpen, Bot, CheckCircle2, CircleHelp, CircleUserRound, Command, FolderKanban, LogOut, Menu, OctagonX, Search, Smartphone, TriangleAlert, WifiOff, X } from "lucide-react";
import { allNavPages, canSee, locate, navigation } from "@/config/navigation";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";
import { OnboardingTour } from "@/components/onboarding-tour";
import { CreateWorkButton } from "@/features/work/create-work-dialog";
import type { AuthUser } from "@/lib/auth";
import { readinessIssues } from "@/services/readiness";
import { ConsoleIdentity } from "./console-identity";
import { MobileNavigation } from "./mobile-navigation";
import { OrganizationSwitcher } from "./organization-switcher";
import { useNavigationDrawer } from "./use-navigation-drawer";
import { useMobileConnection } from "@/features/mobile/use-mobile-connection";
import { mobileSnapshotFresh } from "@/features/mobile/mobile-model";

const activeRunStatuses = new Set(["queued", "running", "waiting_provider"]);

export function ConsoleShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [sidebar, setSidebar] = useState(false);
  const [search, setSearch] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [tourOpen, setTourOpen] = useState(false);
  const [confirmStop, setConfirmStop] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [authUser, setAuthUser] = useState<AuthUser | null>(null);
  const { snapshot, loading, error, dismissError, selectedProjectID, selectProject, readiness, readinessError, stopAllRuns } = useControlPlane();
  const connection = useMobileConnection();
  const agents = snapshot.agents;
  const closeNavigation = useCallback(() => setSidebar(false), []);
  const drawer = useNavigationDrawer(sidebar, closeNavigation);
  const canOperate = authUser?.role === "admin" || authUser?.role === "operator";
  const activeRuns = snapshot.records.runs.filter((run) => activeRunStatuses.has(run.status)).length;
  const pendingApprovals = snapshot.approvals.filter((approval) => approval.status === "pending").length;
  const issues = readinessIssues(readiness);
  const offline = snapshot.backendStatus === "unavailable";

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      try { if (localStorage.getItem("jarvis:onboarding:v1") !== "complete") setTourOpen(true); } catch { /* storage unavailable */ }
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") { event.preventDefault(); setSearchOpen(true); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  useEffect(() => {
    let active = true;
    fetch("/api/auth/me", { cache: "no-store" }).then(async (response) => {
      if (response.status === 401) { router.replace("/login"); return null; }
      return response.ok ? response.json() as Promise<AuthUser> : null;
    }).then((user) => { if (active && user) setAuthUser(user); }).catch(() => undefined);
    return () => { active = false; };
  }, [router]);

  const activeArea = useMemo(() => locate(pathname)?.item.href, [pathname]);
  const results = useMemo(() => {
    const q = search.toLowerCase().trim();
    if (!q) return [];
    return [
      ...allNavPages.filter((page) => canSee(page.access, authUser) && `${page.label} ${page.area} ${page.href}`.toLowerCase().includes(q)).map((page) => ({ label: page.label, detail: page.label === page.area ? page.group : page.area, href: page.href })),
      ...agents.filter((agent) => `${agent.name} ${agent.id} ${agent.mission}`.toLowerCase().includes(q)).map((agent) => ({ label: agent.name, detail: agent.id, href: `/agents/${agent.id}` })),
    ].slice(0, 8);
  }, [search, agents, authUser]);

  const status = offline
    ? { icon: WifiOff, label: "Backend offline", detail: "Reconnect to refresh saved records", tone: "text-warn", chip: "border-warn-line bg-warn-soft text-warn" }
    : readinessError
      ? { icon: TriangleAlert, label: "Readiness unavailable", detail: readinessError, tone: "text-warn", chip: "border-warn-line bg-warn-soft text-warn" }
      : snapshot.backendStatus === "connecting" || loading || !readiness
      ? { icon: Command, label: "Connecting", detail: "Checking the control plane", tone: "text-info", chip: "border-info-line bg-info-soft text-info" }
      : readiness.status === "blocked"
        ? { icon: AlertOctagon, label: "Setup blocked", detail: issues[0]?.detail ?? "Work cannot run", tone: "text-bad", chip: "border-bad-line bg-bad-soft text-bad" }
        : readiness.status === "attention"
          ? { icon: TriangleAlert, label: `${issues.length} need${issues.length === 1 ? "s" : ""} attention`, detail: issues[0]?.detail ?? "", tone: "text-warn", chip: "border-warn-line bg-warn-soft text-warn" }
          : { icon: CheckCircle2, label: "Ready", detail: "All checks pass", tone: "text-ok", chip: "border-ok-line bg-ok-soft text-ok" };
  const StatusIcon = status.icon;

  async function stopRuns() {
    setStopping(true);
    try { await stopAllRuns(); } finally { setStopping(false); setConfirmStop(false); }
  }

  return <ConsoleIdentity.Provider value={authUser}><div className="jarvis-console min-h-screen bg-canvas">
    <a href="#workspace" className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-[90] focus:rounded-md focus:bg-accent-fill focus:px-3 focus:py-2 focus:text-white">Skip to content</a>
    {sidebar && <div aria-hidden className="fixed inset-0 z-40 bg-black/50 lg:hidden" onClick={() => setSidebar(false)} />}
    <aside ref={drawer} role={sidebar ? "dialog" : undefined} aria-modal={sidebar ? true : undefined} aria-label={sidebar ? "All controls" : undefined} className={cn("fixed inset-y-0 left-0 z-50 flex w-[272px] flex-col border-r border-line bg-canvas transition-transform lg:visible lg:translate-x-0", sidebar ? "visible translate-x-0" : "invisible -translate-x-full")}>
      <div data-tour="brand" className="flex h-16 items-center justify-between border-b border-line px-4">
        <Link href="/dashboard" className="flex items-center gap-3"><span className="grid size-9 place-items-center rounded-lg bg-accent-fill text-white"><Command size={18} /></span><b className="text-[15px] font-semibold tracking-[.04em] text-ink">Rori</b></Link>
        <button className="grid size-8 place-items-center rounded-md text-ink-2 hover:bg-hover lg:hidden" onClick={() => setSidebar(false)} aria-label="Close navigation"><X size={18} /></button>
      </div>
      <nav data-tour="navigation" aria-label="Control plane modules" className="scrollbar-thin flex-1 overflow-y-auto px-3 py-3">{navigation.map((group) => <div key={group.label} className="mb-2.5">
        <h2 className="px-3 pb-1 text-[10px] font-bold uppercase tracking-[.14em] text-faint">{group.label}</h2>
        {group.items.map(({ href, label, icon: Icon }) => {
          const active = href === activeArea;
          return <Link key={href} href={href} onClick={closeNavigation} aria-current={active ? "page" : undefined} className={cn("flex h-8 items-center gap-2.5 rounded-lg px-3 text-[13px] font-medium transition focus-visible:outline-2 focus-visible:outline-accent-text", active ? "bg-accent-fill text-white" : "text-ink-2 hover:bg-hover hover:text-ink")}>
            <Icon size={15} className={active ? "text-white" : "text-muted"} /><span className="truncate">{label}</span>
            {href === "/approvals" && pendingApprovals > 0 && <span aria-label={`${pendingApprovals} pending`} className={cn("ml-auto rounded-full px-1.5 text-[10px] font-bold tabular-nums", active ? "bg-white/20 text-white" : "bg-warn-soft text-warn")}>{pendingApprovals > 99 ? "99+" : pendingApprovals}</span>}
          </Link>;
        })}
      </div>)}
        <Link href="/mobile" onClick={closeNavigation} className="mt-1 flex h-8 items-center gap-2.5 rounded-lg px-3 text-[12px] text-muted hover:bg-hover hover:text-ink"><Smartphone size={14} />Mobile control</Link>
      </nav>
      {authUser && <div className="mx-3 mt-2 border-t border-line pt-3 lg:hidden"><p className="mb-2 text-xs text-muted">{authUser.name} · {authUser.role}</p><OrganizationSwitcher user={authUser} label="Mobile organization" /><Link href="/docs/web-console#on-a-phone" onClick={closeNavigation} className="inline-flex min-h-11 items-center gap-2 text-sm text-accent-text"><BookOpen size={16} />Mobile guide</Link></div>}
      <Link href="/dashboard#readiness" onClick={() => setSidebar(false)} className="m-3 flex items-start gap-2.5 rounded-xl border border-line bg-surface p-3 hover:bg-hover md:hidden">
        <StatusIcon size={16} className={cn("mt-0.5 shrink-0", status.tone)} />
        <span className="min-w-0"><b className="block text-[12px] font-semibold text-ink">{status.label}</b><span className="line-clamp-2 text-[11px] text-muted">{status.detail}</span></span>
      </Link>
    </aside>

    <div inert={sidebar || undefined} className="min-w-0 lg:pl-[272px]">
      <header className="mobile-console-header fixed left-0 right-0 top-0 z-30 flex h-16 items-center gap-2 border-b border-line bg-canvas/95 px-3 backdrop-blur sm:gap-3 sm:px-4 lg:left-[272px] lg:px-6">
        <button onClick={() => setSidebar(true)} className="grid size-9 place-items-center rounded-md text-ink-2 hover:bg-hover lg:hidden" aria-label="Open navigation"><Menu size={20} /></button>
        <button data-tour="search" onClick={() => setSearchOpen(true)} aria-label="Search modules and agents" className="flex h-9 shrink-0 items-center gap-2 rounded-md border border-line-strong bg-surface px-2.5 text-left text-xs text-muted hover:border-accent-line sm:w-56 md:w-64 lg:w-72"><Search size={14} /><span className="hidden truncate sm:inline">Search modules and agents</span><kbd className="ml-auto hidden rounded border border-line px-1.5 py-0.5 text-[10px] text-muted lg:block">⌘K</kbd></button>
        <Link href="/mobile" className="min-w-0 truncate text-sm font-semibold tracking-wide text-ink sm:hidden">Rori</Link>
        <label className="hidden h-9 items-center gap-2 rounded-md border border-line-strong bg-surface px-2 text-xs text-ink-2 md:flex" title="Scope dashboards to one project"><FolderKanban size={14} className="text-accent-text" /><select aria-label="Project scope" className="max-w-44 bg-transparent pr-1 text-xs font-semibold outline-none" value={selectedProjectID} onChange={(event) => selectProject(event.target.value)}><option value="">All projects</option>{snapshot.records.projects.filter((project) => project.status !== "archived").map((project) => <option key={project.id} value={project.id}>{project.ref} · {project.title}</option>)}</select></label>
        <div className="ml-auto flex items-center gap-2">
          <Link data-tour="system-status" href="/dashboard#readiness" title={status.detail} className={cn("hidden h-9 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md border px-2.5 text-[11px] font-semibold md:flex", status.chip)}><StatusIcon size={14} />{status.label}</Link>
          {canOperate && activeRuns > 0 && <Button data-tour="global-controls" aria-label="Stop all runs" variant="outline" disabled={!mobileSnapshotFresh(snapshot, connection.online, connection.now) || stopping} className="border-bad-line text-bad hover:bg-bad-soft hover:text-bad" onClick={() => setConfirmStop(true)}><OctagonX size={14} /><span className="hidden sm:inline">Stop all runs</span><span className="rounded-full bg-bad-soft px-1.5 text-[10px]">{activeRuns}</span></Button>}
          {canOperate && <div className="hidden sm:block"><CreateWorkButton /></div>}
          {authUser && <NotificationBell />}
          {authUser && <OrganizationSwitcher user={authUser} className="hidden max-w-44 xl:block" />}
          <Link href="/docs" className="hidden size-9 place-items-center rounded-md text-ink-2 hover:bg-hover sm:grid" aria-label="Documentation" title="Documentation"><BookOpen size={16} /></Link>
          <button onClick={() => { setTourOpen(true); setSearchOpen(false); }} className="hidden size-9 place-items-center rounded-md text-ink-2 hover:bg-hover sm:grid" aria-label="Product tour" title="Product tour"><CircleHelp size={16} /></button>
          <div className="flex items-center gap-2 border-l border-line pl-2 sm:pl-3"><CircleUserRound size={22} className="hidden text-muted sm:block" /><div className="hidden xl:block"><b className="block text-[11px] text-ink">{authUser?.name ?? "Signed in"}</b><span className="text-[10px] capitalize text-muted">{authUser?.role ?? "verifying"}</span></div><button title="Sign out" aria-label="Sign out" className="grid size-8 place-items-center rounded-md text-ink-2 hover:bg-hover" onClick={() => void fetch("/api/auth/logout", { method: "POST" }).finally(() => { router.replace("/login"); router.refresh(); })}><LogOut size={14} /></button></div>
        </div>
      </header>
      <main id="workspace" data-tour="workspace" className="mobile-workspace min-h-screen min-w-0 px-4 pb-12 pt-20 sm:px-6 lg:px-7">{error && <div role="alert" className="mb-5 flex items-start gap-2 rounded-lg border border-bad-line bg-bad-soft px-4 py-3 text-sm text-bad"><TriangleAlert size={16} className="mt-0.5 shrink-0" /><span className="min-w-0 flex-1 break-words">{error}</span><button aria-label="Dismiss error" onClick={dismissError} className="shrink-0 rounded p-0.5 hover:bg-bad-line"><X size={16} /></button></div>}{children}</main>
    </div>
    <div inert={sidebar || undefined}><MobileNavigation approvals={pendingApprovals} onMore={() => setSidebar(true)} /></div>

    {confirmStop && <div role="dialog" aria-modal="true" aria-labelledby="stop-title" className="fixed inset-0 z-[80] grid place-items-center bg-black/60 p-4" onMouseDown={() => !stopping && setConfirmStop(false)}>
      <div className="w-full max-w-md rounded-xl border border-line bg-surface p-5" onMouseDown={(event) => event.stopPropagation()}>
        <h2 id="stop-title" className="flex items-center gap-2 text-base font-semibold text-ink"><OctagonX size={18} className="text-bad" />Stop {activeRuns} active run{activeRuns === 1 ? "" : "s"}?</h2>
        <p className="mt-2 text-sm text-ink-2">Every queued, running, or paused run is canceled at its next checkpoint. Completed reports, evidence, and decisions are kept. This cannot be undone; the work must be started again.</p>
        <div className="mt-5 flex justify-end gap-2"><Button variant="outline" disabled={stopping} onClick={() => setConfirmStop(false)}>Keep running</Button><Button variant="danger" disabled={stopping || !mobileSnapshotFresh(snapshot, connection.online, connection.now)} onClick={() => void stopRuns()} autoFocus>{stopping ? "Stopping…" : "Stop all runs"}</Button></div>
      </div>
    </div>}

    {searchOpen && <div className="fixed inset-0 z-[70] bg-black/50 p-4" onMouseDown={() => setSearchOpen(false)}><div role="dialog" aria-label="Search" className="mx-auto mt-[10vh] max-w-xl overflow-hidden rounded-xl border border-line bg-surface" onMouseDown={(e) => e.stopPropagation()}><div className="flex items-center gap-3 border-b border-line px-4"><Search size={17} className="text-muted" /><input autoFocus aria-label="Search modules and agents" value={search} onChange={(e) => setSearch(e.target.value)} onKeyDown={(e) => { if (e.key === "Escape") setSearchOpen(false); }} placeholder="Search modules and agents…" className="h-13 flex-1 bg-transparent text-ink outline-none" /><button aria-label="Close search" onClick={() => setSearchOpen(false)} className="text-muted hover:text-ink"><X size={17} /></button></div><div className="max-h-80 overflow-y-auto p-2">{search && results.length === 0 && <div className="p-8 text-center text-sm text-muted">Nothing matches “{search}”.</div>}{results.map((result) => <Link key={result.href} href={result.href} onClick={() => setSearchOpen(false)} className="flex items-center rounded-md px-3 py-2.5 text-ink hover:bg-hover"><Bot size={15} className="mr-3 text-accent-text" /><span className="font-medium">{result.label}</span><small className="ml-auto text-muted">{result.detail}</small></Link>)}</div></div></div>}
    <OnboardingTour open={tourOpen} onClose={() => setTourOpen(false)} />
  </div></ConsoleIdentity.Provider>;
}
