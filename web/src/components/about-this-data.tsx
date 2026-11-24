"use client";

import Link from "next/link";
import { CircleDashed, Info, TriangleAlert } from "lucide-react";
import { historyHrefForPath, moduleStatusForPath } from "@/config/module-status";

/** Where a page's data comes from and what it cannot prove, folded into the page header. */
export function AboutThisData({ path }: { path: string }) {
  const record = moduleStatusForPath(path);
  const history = historyHrefForPath(path);
  if (record.status === "demonstration" || record.status === "planned") {
    const demo = record.status === "demonstration";
    return <p role="note" data-module-status={record.status} className="mt-2 inline-flex items-center gap-1.5 rounded-full border border-warn-line bg-warn-soft px-2.5 py-1 text-[11px] font-semibold text-warn">
      {demo ? <TriangleAlert size={13} /> : <CircleDashed size={13} />}{demo ? "Demonstration data · nothing here reflects or changes your live system" : "Planned module · not built yet"}
    </p>;
  }
  return <details data-module-status={record.status} className="group mt-2 text-xs text-muted">
    <summary className="inline-flex cursor-pointer list-none items-center gap-1.5 rounded-md py-0.5 font-medium hover:text-ink-2 focus-visible:outline-2 focus-visible:outline-accent-text [&::-webkit-details-marker]:hidden">
      <Info size={13} aria-hidden />About this data{record.status === "derived" && <span className="text-faint">· read-only view</span>}
    </summary>
    <div role="note" className="mt-2 max-w-3xl space-y-1.5 rounded-lg border border-line bg-surface-2 px-3 py-2.5 leading-5 text-ink-2">
      <p><b className="font-semibold text-ink">Source</b> · {record.source}</p>
      {record.limitations && <p><b className="font-semibold text-ink">Limits</b> · {record.limitations}</p>}
      {history && <p>Shows recent records, up to 100 per collection. <Link href={history} prefetch={false} className="font-semibold text-accent-text underline">Browse the complete history</Link></p>}
    </div>
  </details>;
}
