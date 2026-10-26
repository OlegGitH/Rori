"use client";
/* The Mission Control target is resolved by a server redirect and must use document navigation. */
/* eslint-disable @next/next/no-html-link-for-pages */

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Atom, Activity, BookOpen, CalendarDays, ChevronLeft, FileClock, Globe2, History, LogOut, Menu, Radar, Target, UserRound, X } from "lucide-react";
import { cn } from "@radar/lib/utils";
import type { RadarAuthUser } from "@radar/lib/auth";

const navigation = [
  { group: "Overview", items: [{ href: "/radar", label: "Overview", icon: Radar }] },
  { group: "Intelligence", items: [
    { href: "/science", label: "Science & discoveries", icon: Atom },
    { href: "/events", label: "Events", icon: Globe2 },
    { href: "/predictions", label: "Predictions", icon: Target },
    { href: "/timeline", label: "Timeline", icon: CalendarDays },
  ] },
  { group: "Briefings", items: [
    { href: "/changes", label: "What Changed", icon: History },
    { href: "/reports/weekly/latest", label: "Weekly Report", icon: BookOpen },
  ] },
];

export function RadarShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [sidebar, setSidebar] = useState(false);
  const [user, setUser] = useState<RadarAuthUser | null>(null);
  useEffect(() => {
    let active = true;
    fetch("/api/auth/me", { cache: "no-store" }).then(async (response) => {
      if (response.status === 401) { router.replace(`/login?returnTo=${encodeURIComponent(pathname)}`); return null; }
      return response.ok ? response.json() as Promise<RadarAuthUser> : null;
    }).then((value) => { if (active && value) setUser(value); }).catch(() => undefined);
    return () => { active = false; };
  }, [pathname, router]);
  return <div className="radar-dark min-h-screen bg-[#f5f1e8]">
    <aside className={cn("fixed inset-y-0 left-0 z-50 flex w-[244px] flex-col border-r border-[#ddd5c9] bg-[#eee8de] text-[#514d47] transition-transform lg:translate-x-0", sidebar ? "translate-x-0" : "-translate-x-full")}>
      <div className="flex h-16 items-center justify-between border-b border-[#ddd5c9] px-4"><Link prefetch={false} href="/radar" className="flex items-center gap-2.5"><span className="grid size-8 place-items-center rounded-md bg-[#59695b] text-[#fcfaf5]"><Globe2 size={17} /></span><span><b className="block text-xs tracking-wide text-[#2a2824]">WORLD FUTURE RADAR</b><small className="block text-[9px] font-semibold uppercase tracking-[.14em] text-[#6f6961]">Intelligence workspace</small></span></Link><button className="lg:hidden" onClick={() => setSidebar(false)} aria-label="Close navigation"><X size={18} /></button></div>
      <nav className="flex-1 px-3 py-5">{navigation.map((section) => <div key={section.group} className="mb-5"><div className="mb-2 px-3 text-[10px] font-bold uppercase tracking-[.18em] text-[#7d766d]">{section.group}</div>{section.items.map(({ href, label, icon: Icon }) => { const selected = pathname === href || (href !== "/radar" && pathname.startsWith(href + "/")) || (href === "/radar" && pathname.startsWith("/radar/")); return <Link prefetch={false} key={href} href={href} onClick={() => setSidebar(false)} className={cn("mb-1 flex h-10 items-center gap-2.5 rounded-md px-3 text-[12px] font-medium transition-colors", selected ? "bg-[#59695b] font-semibold text-[#fcfaf5]" : "text-[#6f6961] hover:bg-[#e3dbcf] hover:text-[#2a2824]")}><Icon size={14} />{label}</Link>; })}</div>)}</nav>
    </aside>
    <div className="lg:pl-[244px]">
      <header className="fixed left-0 right-0 top-0 z-40 flex h-16 items-center gap-3 border-b border-[#ddd5c9] bg-[#fcfaf5]/95 px-4 backdrop-blur lg:left-[244px] lg:px-7"><button onClick={() => setSidebar(true)} className="text-slate-600 lg:hidden" aria-label="Open navigation"><Menu size={20} /></button><div><b className="block text-xs text-slate-900">World intelligence workspace</b><span className="text-[10px] text-slate-500">Facts, analysis, forecasts, and falsification conditions</span></div><span className="ml-auto hidden rounded-full border border-[#c5ced1] bg-[#e5eaeb] px-2 py-1 text-[9px] font-bold uppercase tracking-wide text-[#52646c] sm:inline">Research & analysis</span><a href="/api/mission-control" className="hidden h-9 items-center gap-2 rounded-md border px-3 text-xs font-semibold text-slate-600 hover:bg-slate-50 md:flex"><ChevronLeft size={13} />Mission Control</a><div className="flex items-center gap-2 border-l pl-3"><UserRound size={19} className="text-slate-500" /><span className="hidden text-[10px] font-semibold xl:inline">{user?.name ?? "Signed in"}</span><button title="Sign out" aria-label="Sign out" className="grid size-8 place-items-center rounded-md text-slate-500 hover:bg-slate-100" onClick={() => void fetch("/api/auth/logout", { method: "POST" }).finally(() => { router.replace("/login"); router.refresh(); })}><LogOut size={14} /></button></div></header>
      <main className="min-h-screen px-4 pb-10 pt-20 sm:px-6 lg:px-8">{children}</main>
      <footer className="border-t bg-white px-6 py-4 text-[10px] text-slate-400"><div className="flex max-w-screen-2xl flex-wrap items-center gap-x-4 gap-y-2"><span className="inline-flex items-center gap-2"><Activity size={12} className="text-emerald-500" />Authenticated workspace</span><span className="inline-flex items-center gap-2"><FileClock size={12} />Saved records retain their history.</span><span>Publisher sources are not independent verification · analytical catalog is demonstration data</span></div></footer>
    </div>
  </div>;
}
