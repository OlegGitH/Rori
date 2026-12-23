"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useControlPlane } from "@/hooks/use-control-plane";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import { browserControlPlaneService } from "@/services/browser-control-plane";
import { workService } from "@/services/work";
import type { Approval, BackendDevice, BackendRunRecord } from "@/types/control-plane";
import type { WorkRecord } from "@/types/work";
import { activeMobileRun, canMobileAdminister, canMobileOperate, mobileSnapshotFresh } from "./mobile-model";

export type MobileAction =
  | { kind: "approval"; record: Approval; decision: "approve" | "deny" }
  | { kind: "cancel"; record: BackendRunRecord }
  | { kind: "device"; record: BackendDevice; status: "active" | "suspended" }
  | { kind: "launch"; record: WorkRecord };

export function useMobileActions(afterWork: () => Promise<void>) {
  const { snapshot, refresh } = useControlPlane();
  const user = useConsoleIdentity();
  const router = useRouter();
  const [action, setAction] = useState<MobileAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");
  const inFlight = useRef(false);

  const confirm = async () => {
    if (!action || inFlight.current) return;
    if (!canMobileOperate(user) || !mobileSnapshotFresh(snapshot, navigator.onLine, Date.now())) { setError("Reconnect and refresh before changing saved work."); return; }
    inFlight.current = true; setBusy(true); setError(""); setFeedback("");
    try {
      if (action.kind === "approval") {
        const saved = snapshot.approvals.find((item) => item.recordId === action.record.recordId);
        if (!saved || saved.status !== "pending" || !saved.recordId || !saved.proposal || !saved.proposalHash || saved.proposalHash !== action.record.proposalHash) throw Error("This proposal is no longer available. Refresh the approval queue.");
        await browserControlPlaneService.actOnApproval(saved.recordId, action.decision);
        setFeedback(action.decision === "approve" ? "Approval saved. The exact proposed action may now execute." : "Denial saved. This proposal cannot execute.");
      } else if (action.kind === "cancel") {
        const run = snapshot.records.runs.find((item) => item.id === action.record.id);
        if (!run || !activeMobileRun(run.status)) throw Error("This run is no longer active. Refresh its status.");
        await browserControlPlaneService.cancelRun(run.id);
        setFeedback("Cancellation requested. Work stops at its next checkpoint; saved results are retained.");
      } else if (action.kind === "device") {
        const device = snapshot.devices.find((item) => item.id === action.record.id);
        if (!canMobileAdminister(user) || !device || device.status !== action.record.status) throw Error("Device authority or status changed. Refresh before continuing.");
        await browserControlPlaneService.updateDevice(device.id, action.status);
        setFeedback(action.status === "suspended" ? "Device suspension saved. Check the job history for any action already executing." : "Device reactivated with its existing grants.");
      } else {
        const run = await workService.launch(action.record.id);
        setFeedback("Saved task submitted. The backend continues execution when you close this app.");
        router.push(`/missions?run=${encodeURIComponent(run.id)}`);
      }
      setAction(null); await refresh(); await afterWork();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "The change could not be saved"); }
    finally { inFlight.current = false; setBusy(false); }
  };
  return { action, busy, error, feedback, confirm, request: (next: MobileAction) => { setError(""); setFeedback(""); setAction(next); }, close: () => { if (!inFlight.current) { setAction(null); setError(""); } } };
}
