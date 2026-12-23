"use client";

import { useEffect, useRef, useState } from "react";
import { Download, Smartphone, X } from "lucide-react";
import Link from "next/link";
import { Button } from "@/components/ui/button";

interface InstallPrompt extends Event { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> }

export function MobileInstall() {
  const [prompt, setPrompt] = useState<InstallPrompt | null>(null);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const capture = (event: Event) => { event.preventDefault(); setPrompt(event as InstallPrompt); };
    const installed = () => { setPrompt(null); setMessage("Added to your home screen."); };
    window.addEventListener("beforeinstallprompt", capture); window.addEventListener("appinstalled", installed);
    return () => { window.removeEventListener("beforeinstallprompt", capture); window.removeEventListener("appinstalled", installed); };
  }, []);
  useEffect(() => { if (open) dialog.current?.showModal(); else dialog.current?.close(); }, [open]);
  const install = async () => {
    if (!prompt) { setOpen(true); return; }
    setBusy(true);
    try { await prompt.prompt(); const choice = await prompt.userChoice; setMessage(choice.outcome === "accepted" ? "Install request accepted by your browser." : "You can install later."); }
    catch { setOpen(true); }
    finally { setPrompt(null); setBusy(false); }
  };
  return <>
    <div className="flex items-center gap-3 rounded-2xl border border-line bg-surface p-4"><span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent-text"><Smartphone size={21} /></span><div className="min-w-0 flex-1"><h2 className="text-sm font-semibold">Rori in your pocket</h2><p className="mt-1 text-xs leading-5 text-muted">Add Mission Control to your home screen.</p>{message && <p role="status" className="mt-1 text-xs text-accent-text">{message}</p>}</div><Button className="h-11 shrink-0" variant="outline" disabled={busy} onClick={() => void install()}><Download size={16} />{busy ? "Opening…" : "Install"}</Button></div>
    <dialog ref={dialog} onCancel={() => setOpen(false)} aria-labelledby="mobile-install-title" className="mobile-dialog m-auto max-h-[90dvh] w-[min(94vw,480px)] overflow-y-auto rounded-2xl border border-line bg-surface p-5 text-ink backdrop:bg-black/50">
      <div className="flex items-center justify-between gap-3"><h2 id="mobile-install-title" className="text-lg font-semibold">Add Rori to your phone</h2><button aria-label="Close installation guide" className="grid size-11 place-items-center rounded-lg hover:bg-hover" onClick={() => setOpen(false)}><X size={20} /></button></div>
      <ol className="mt-4 space-y-4 text-sm leading-6"><li><b>iPhone / iPad</b><p className="text-muted">Open the hosted Rori address in Safari. Use Share → Add to Home Screen → Add.</p></li><li><b>Android</b><p className="text-muted">Open the hosted address in Chrome. Use its menu → Install app or Add to Home screen. The exact option depends on your browser.</p></li></ol>
      <p className="mt-4 rounded-lg bg-warn-soft p-3 text-xs leading-5 text-warn">Your phone needs a reachable HTTPS address. The computer&apos;s localhost address works only on that computer. Sign in with your own account; API keys stay on the server.</p>
      <p className="mt-3 text-xs leading-5 text-muted">An internet connection is required. Submitted jobs continue on the backend when you close the app. Push notifications and offline actions are not available yet.</p>
      <Link href="/docs/web-console#on-a-phone" onClick={() => setOpen(false)} className="mt-4 inline-flex min-h-11 items-center text-sm font-semibold text-accent-text underline">Read the mobile guide</Link>
    </dialog>
  </>;
}
