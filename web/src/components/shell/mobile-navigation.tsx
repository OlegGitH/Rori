"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ClipboardCheck, FolderKanban, House, ListTodo, Menu } from "lucide-react";
import { cn } from "@/lib/utils";

export const mobileNavigation = [
  { href: "/mobile", label: "Home", icon: House },
  { href: "/mobile/projects", label: "Projects", icon: FolderKanban },
  { href: "/mobile/work", label: "Work", icon: ListTodo },
  { href: "/mobile/approvals", label: "Approvals", icon: ClipboardCheck },
] as const;

export function MobileNavigation({ approvals, onMore }: { approvals: number; onMore: () => void }) {
  const pathname = usePathname();
  const selected = pathname === "/dashboard" ? "/mobile" : /^\/(projects|portfolio)(\/|$)/.test(pathname) ? "/mobile/projects" : /^\/(work|missions)(\/|$)/.test(pathname) ? "/mobile/work" : pathname === "/approvals" ? "/mobile/approvals" : pathname;
  return <nav aria-label="Mobile navigation" className="mobile-navigation fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 border-t border-line-strong bg-surface/95 px-2 pt-1 backdrop-blur lg:hidden">
    {mobileNavigation.map(({ href, label, icon: Icon }) => <Link key={href} href={href} aria-current={selected === href ? "page" : undefined} className={cn("relative flex min-h-14 min-w-0 flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-semibold focus-visible:outline-2 focus-visible:outline-accent-text", selected === href ? "bg-accent-soft text-accent-text" : "text-muted hover:bg-hover")}>
      <Icon size={20} aria-hidden />{label}{href === "/mobile/approvals" && approvals > 0 && <span aria-label={`${approvals} pending`} className="absolute right-2 top-0.5 rounded-full bg-warn-fill px-1.5 text-[10px] text-white">{approvals > 99 ? "99+" : approvals}</span>}
    </Link>)}
    <button onClick={onMore} aria-label="More controls" className="flex min-h-14 flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-semibold text-muted hover:bg-hover"><Menu size={20} aria-hidden />More</button>
  </nav>;
}
