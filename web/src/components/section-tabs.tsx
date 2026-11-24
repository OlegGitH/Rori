"use client";

import Link from "next/link";
import { useEffect, useRef } from "react";
import { canSee, locate } from "@/config/navigation";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import { cn } from "@/lib/utils";

/** Tabs for the pages that share one sidebar entry, shown above each of them. */
export function SectionTabs({ path }: { path: string }) {
  const viewer = useConsoleIdentity();
  const current = useRef<HTMLAnchorElement>(null);
  const place = locate(`/${path}`);
  const tabs = place?.item.tabs?.filter((tab) => tab.href === place.tab.href || canSee(tab.access, viewer)) ?? [];
  const activeHref = place?.tab.href;
  // On narrow screens the strip scrolls; keep the open tab in view.
  useEffect(() => { current.current?.scrollIntoView({ block: "nearest", inline: "nearest" }); }, [activeHref]);
  if (!place || tabs.length < 2) return null;
  return <nav aria-label={`${place.item.label} pages`} className="scrollbar-thin -mt-1 mb-5 flex gap-1 overflow-x-auto border-b border-line">
    {tabs.map((tab) => {
      const active = tab.href === place.tab.href;
      return <Link key={tab.href} ref={active ? current : undefined} href={tab.href} aria-current={active ? "page" : undefined} className={cn("-mb-px inline-flex h-10 shrink-0 items-center whitespace-nowrap border-b-2 px-3 text-[13px] font-medium transition focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent-text", active ? "border-accent text-ink" : "border-transparent text-muted hover:border-line-strong hover:text-ink")}>{tab.label}</Link>;
    })}
  </nav>;
}
