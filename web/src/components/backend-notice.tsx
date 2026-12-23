"use client";

import { WifiOff } from "lucide-react";
import { moduleStatusForPath } from "@/config/module-status";
import { useControlPlane } from "@/hooks/use-control-plane";

/** Says when records on a backend-driven page are not yet, or no longer, confirmed. */
export function BackendNotice({ path }: { path: string }) {
  const { snapshot } = useControlPlane();
  const { status } = moduleStatusForPath(path);
  if (status !== "operational" && status !== "derived") return null;
  if (snapshot.backendStatus === "connecting") return <div role="status" className="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-xs text-muted">Connecting to the backend. Records and capability state have not been confirmed.</div>;
  if (snapshot.backendStatus === "unavailable") return <div role="status" className="mb-4 flex items-start gap-2 rounded-lg border border-warn-line bg-warn-soft px-3 py-2 text-xs text-warn"><WifiOff size={15} className="mt-px shrink-0" /><span><b>Backend unavailable.</b> Records on this page cannot be confirmed and may be stale.</span></div>;
  return null;
}
