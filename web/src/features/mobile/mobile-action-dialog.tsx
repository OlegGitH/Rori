"use client";

import { useEffect, useRef } from "react";
import { ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { MobileAction } from "./use-mobile-actions";

export function MobileActionDialog({ action, busy, error, enabled, onClose, onConfirm }: { action: MobileAction; busy: boolean; error: string; enabled: boolean; onClose: () => void; onConfirm: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => { const node = dialog.current; node?.showModal(); return () => node?.close(); }, []);
  const title = action.kind === "approval" ? `${action.decision === "approve" ? "Approve" : "Deny"} this exact action?` : action.kind === "cancel" ? "Cancel this run?" : action.kind === "launch" ? "Launch this saved task?" : action.status === "suspended" ? "Suspend this computer?" : "Reactivate this computer?";
  const label = action.kind === "approval" ? action.decision === "approve" ? "Confirm approval" : "Confirm denial" : action.kind === "cancel" ? "Confirm cancellation" : action.kind === "launch" ? "Confirm launch" : "Confirm device change";
  return <dialog ref={dialog} onCancel={(event) => { event.preventDefault(); if (!busy) onClose(); }} aria-labelledby="mobile-action-title" aria-describedby="mobile-action-description" className="mobile-dialog m-auto max-h-[90dvh] w-[min(94vw,540px)] overflow-y-auto rounded-2xl border border-line bg-surface p-5 text-ink backdrop:bg-black/60">
    <ShieldCheck size={25} className="mb-3 text-accent-text" /><h2 id="mobile-action-title" className="text-lg font-semibold">{title}</h2>
    <p id="mobile-action-description" className="mt-2 text-sm leading-6 text-muted">{action.kind === "approval" ? "Your decision applies only to the saved proposal below. Approval can start an action on the target computer." : action.kind === "cancel" ? "Cancellation is asynchronous. Saved results stay available; an action already executing may finish." : action.kind === "launch" ? "This starts a durable run and may incur model costs. Review the frozen brief below. Existing budgets and tool permissions apply." : action.status === "suspended" ? "This blocks new work for this device. It does not guarantee that a command already running has stopped." : "This restores the computer's existing capabilities. It does not create new grants."}</p>
    <div className="mt-4 rounded-xl border border-line bg-surface-2 p-3 text-sm">
      <b className="block break-words">{action.kind === "approval" ? action.record.action : action.kind === "device" ? action.record.name : action.kind === "launch" ? action.record.title : action.record.message}</b>
      {action.kind === "approval" && <><p className="mt-2 break-all text-xs">Target: {action.record.target}</p><p className="mt-2 text-xs">Blast radius: {action.record.blastRadius}</p><p className="mt-2 break-all font-mono text-[11px]">Proposal hash: {action.record.proposalHash}</p><pre aria-label="Exact proposed payload" className="mt-3 max-h-64 overflow-y-auto whitespace-pre-wrap break-words text-xs leading-5">{JSON.stringify(action.record.proposal, null, 2)}</pre></>}
      {action.kind === "launch" && <pre aria-label="Frozen task brief" className="mt-3 max-h-64 overflow-y-auto whitespace-pre-wrap break-words text-xs leading-5">{action.record.prompt}</pre>}
      <p className="mt-2 break-all font-mono text-[10px] text-muted">{action.record.id}</p>
    </div>
    {error && <p role="alert" className="mt-3 rounded-lg bg-bad-soft p-3 text-sm text-bad">{error}</p>}
    {!enabled && <p role="status" className="mt-3 text-sm text-warn">Actions are unavailable until your connection and authority are confirmed.</p>}
    <div className="mt-5 grid grid-cols-2 gap-3"><Button autoFocus className="h-12" variant="outline" disabled={busy} onClick={onClose}>Go back</Button><Button className="h-12" variant={action.kind === "cancel" || (action.kind === "approval" && action.decision === "deny") || (action.kind === "device" && action.status === "suspended") ? "danger" : "default"} disabled={busy || !enabled} onClick={onConfirm}>{busy ? "Saving…" : label}</Button></div>
  </dialog>;
}
