"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Activity, ArrowUpRight, Bot, CheckCircle2, Coins, FolderKanban, Laptop, RefreshCw, Rocket, ShieldAlert, Smartphone, WifiOff } from "lucide-react";
import { useControlPlane } from "@/hooks/use-control-plane";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import { mobileNavigation } from "@/components/shell/mobile-navigation";
import { CreateWorkButton } from "@/features/work/create-work-dialog";
import { canMobileAdminister, canMobileOperate, mobileSnapshotFresh, mobileViewModel, type MobileSection } from "./mobile-model";
import { useMobileConnection } from "./use-mobile-connection";
import { useMobileWork } from "./use-mobile-work";
import { useMobileActions } from "./use-mobile-actions";
import { MobileActionDialog } from "./mobile-action-dialog";
import { MobileInstall } from "./mobile-install";
import { MobileApprovals, MobileDevices, MobileProjects, MobileRuns, MobileWork, savedTime } from "./mobile-sections";

const headings: Record<MobileSection, string> = { overview: "Your command center", projects: "Your projects", work: "Work board", approvals: "Approval queue", devices: "Connected computers" };

export function MobilePage({ section = "overview" }: { section?: MobileSection }) {
  const { snapshot, loading, selectedProjectID, selectProject, readiness, refresh, refreshReadiness } = useControlPlane();
  const user = useConsoleIdentity();
  const router = useRouter();
  const connection = useMobileConnection();
  const work = useMobileWork();
  const actions = useMobileActions(work.refresh);
  const [refreshing, setRefreshing] = useState(false);
  const view = mobileViewModel(snapshot, work.records, selectedProjectID);
  const fresh = mobileSnapshotFresh(snapshot, connection.online, connection.now);
  const enabled = fresh && canMobileOperate(user);
  const title = headings[section];
  const refreshAll = async () => { setRefreshing(true); try { await Promise.all([refresh(), refreshReadiness(), work.refresh()]); } finally { setRefreshing(false); } };

  return <div className="mobile-control mx-auto max-w-4xl space-y-5">
    <header className="flex items-start gap-3"><div className="min-w-0 flex-1"><p className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-[.12em] text-accent-text"><Smartphone size={14} />Mobile Mission Control</p><h1 className="mt-2 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">{title}</h1><p className="mt-2 text-sm leading-6 text-muted">{section === "overview" ? "Know what is running. Decide what happens next." : "The same saved records, identity and authority as your desktop."}</p></div><button aria-label="Refresh mobile data" disabled={refreshing || connection.online === false} onClick={() => void refreshAll()} className="grid size-11 shrink-0 place-items-center rounded-xl border border-line-strong bg-surface text-ink-2 disabled:opacity-50"><RefreshCw size={19} className={refreshing ? "animate-spin" : ""} /></button></header>
    <div className={`flex items-start gap-3 rounded-2xl border p-4 ${fresh ? "border-ok-line bg-ok-soft" : "border-warn-line bg-warn-soft"}`} role="status">{fresh ? <CheckCircle2 size={20} className="mt-0.5 shrink-0 text-ok" /> : <WifiOff size={20} className="mt-0.5 shrink-0 text-warn" />}<div className="min-w-0"><b className="text-sm">{connection.online === false ? "You are offline" : fresh ? "Connected to your control plane" : loading ? "Connecting to Rori" : "Connection needs a refresh"}</b><p className="mt-1 text-xs leading-5 text-muted">{fresh ? "Saved records refresh every 5 seconds while this app is active." : "Displayed records may be stale. Actions stay disabled until the connection is confirmed."}</p><p className="mt-1 text-[11px] text-muted">Last successful check: {savedTime(snapshot.fetchedAt)}</p></div></div>
    {actions.feedback && <p role="status" className="rounded-xl border border-ok-line bg-ok-soft p-4 text-sm text-ok">{actions.feedback}</p>}
    <div className="flex flex-wrap items-end gap-3"><label className="min-w-0 flex-1 text-xs font-semibold text-ink-2">Project scope<select aria-label="Mobile project scope" value={selectedProjectID} onChange={(event) => selectProject(event.target.value)} className="mt-1 h-12 w-full rounded-xl border border-line-strong bg-surface px-3 text-base font-normal"><option value="">All projects</option>{snapshot.records.projects.filter((project) => project.status !== "archived").map((project) => <option key={project.id} value={project.id}>{project.title}</option>)}</select></label>{canMobileOperate(user) && fresh && <CreateWorkButton projectID={selectedProjectID} label="New work" onSaved={() => { void work.refresh(); router.push("/mobile/work"); }} />}</div>
    <nav aria-label="Mobile workspace views" className="hidden flex-wrap gap-2 lg:flex">{mobileNavigation.map(({ href, label, icon: Icon }) => <Link key={href} href={href} aria-current={(section === "overview" ? href === "/mobile" : href.endsWith(`/${section}`)) ? "page" : undefined} className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-line bg-surface px-4 text-sm aria-[current=page]:border-accent-line aria-[current=page]:bg-accent-soft aria-[current=page]:text-accent-text"><Icon size={17} />{label}</Link>)}<Link href="/mobile/devices" className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-line bg-surface px-4 text-sm"><Laptop size={17} />Computers</Link></nav>
    {user && !canMobileOperate(user) && <p className="text-xs text-muted">Read-only access · {user.role}. Your account&apos;s permissions apply on every device.</p>}
    {section === "overview" && <>
      <section aria-label="Mobile summary" className="grid grid-cols-2 gap-3">{[{ label: "In progress", value: view.activeRuns.length, icon: Rocket, href: "/mobile/work", tone: "bg-info-soft text-info" }, { label: "Need approval", value: view.approvals.length, icon: ShieldAlert, href: "/mobile/approvals", tone: "bg-warn-soft text-warn" }, { label: "Projects", value: view.projects.length, icon: FolderKanban, href: "/mobile/projects", tone: "bg-accent-soft text-accent-text" }, { label: "Tokens recorded", value: view.tokens.toLocaleString("en-US"), icon: Coins, href: "/costs", tone: "bg-ok-soft text-ok" }].map(({ label, value, icon: Icon, href, tone }) => <Link key={label} href={href} className="rounded-2xl border border-line bg-surface p-4"><span className={`grid size-9 place-items-center rounded-xl ${tone}`}><Icon size={19} /></span><b className="mt-3 block text-2xl font-semibold tabular-nums">{loading ? "—" : value}</b><span className="mt-1 block text-xs text-muted">{label}</span></Link>)}</section>
      <div className="flex items-center justify-between gap-3 rounded-2xl border border-line bg-surface p-4"><div><p className="text-xs text-muted">Estimated project spend · saved usage</p><b className="mt-1 block text-xl tabular-nums">{loading ? "—" : `$${view.cost.toFixed(4)}`}</b></div><Link href="/costs" className="inline-flex min-h-11 items-center gap-2 text-sm font-semibold text-accent-text">Budgets <ArrowUpRight size={16} /></Link></div>
      <section aria-labelledby="mobile-active-heading"><div className="mb-3 flex items-center justify-between"><h2 id="mobile-active-heading" className="text-lg font-semibold">Work in motion</h2><Link href="/missions" className="inline-flex min-h-11 items-center text-sm text-accent-text">All runs →</Link></div><MobileRuns runs={view.activeRuns} enabled={enabled} onAction={actions.request} /></section>
      <section aria-label="Mobile shortcuts" className="grid grid-cols-2 gap-3">{[{ label: "Computers", detail: "Contact, grants & jobs", href: "/mobile/devices", icon: Laptop }, { label: "Alien Agents", detail: "Context & handoffs", href: "/alien-agents", icon: Bot }, { label: "Activity", detail: "Saved action history", href: "/activity", icon: Activity }, { label: "Setup & health", detail: readiness ? readiness.status.replaceAll("_", " ") : "Check unavailable", href: "/dashboard#readiness", icon: CheckCircle2 }].map(({ label, detail, href, icon: Icon }) => <Link href={href} key={label} className="flex min-h-24 items-start gap-3 rounded-2xl border border-line bg-surface p-4"><Icon size={19} className="mt-1 shrink-0 text-accent-text" /><span className="min-w-0"><b className="block text-sm">{label}</b><small className="mt-1 block text-xs leading-5 text-muted">{detail}</small></span></Link>)}</section>
      <MobileInstall />
    </>}
    {section === "projects" && <MobileProjects view={view} />}
    {section === "work" && <MobileWork view={view} loading={work.loading} error={work.error} enabled={enabled} onAction={actions.request} />}
    {section === "approvals" && <MobileApprovals view={view} enabled={enabled} onAction={actions.request} />}
    {section === "devices" && <MobileDevices devices={snapshot.devices} now={connection.now} enabled={fresh && canMobileAdminister(user)} onAction={actions.request} />}
    <footer className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-line pt-3 text-xs text-muted"><Link className="inline-flex min-h-11 items-center text-accent-text underline" href="/docs/web-console#on-a-phone">Mobile guide</Link><Link className="inline-flex min-h-11 items-center text-accent-text underline" href="/dashboard">Full command center</Link><span>Jobs run on the backend. Keep this screen open for updates.</span></footer>
    {actions.action && <MobileActionDialog action={actions.action} busy={actions.busy} error={actions.error} enabled={actions.action.kind === "device" ? fresh && canMobileAdminister(user) : enabled} onClose={actions.close} onConfirm={() => void actions.confirm()} />}
  </div>;
}
