"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, BookOpen, Check, KeyRound, X } from "lucide-react";
import { Button } from "@/components/ui/button";

interface TourStep {
  title: string;
  eyebrow: string;
  description: string;
  target?: string;
  bullets?: string[];
}

const steps: TourStep[] = [
  {
    eyebrow: "Welcome to Rori",
    title: "Your autonomous-agent control plane",
    description: "This short tour shows where to check readiness, start and monitor work, manage models and budgets, and stop agent activity.",
    bullets: ["About 60 seconds", "No configuration will be changed", "Restart this guide from the Tour button"],
  },
  {
    eyebrow: "Step 1 · Explore",
    title: "Modules are grouped by operational purpose",
    description: "The sidebar lists live modules. Read-only views are marked VIEW. Demonstration and planned modules are hidden until you turn them on at the bottom of the list.",
    target: "navigation",
  },
  {
    eyebrow: "Step 2 · Find",
    title: "Search the whole control plane",
    description: "Press ⌘K (Ctrl+K) to jump to any module or agent without leaving the current screen.",
    target: "search",
  },
  {
    eyebrow: "Step 3 · Verify",
    title: "Check readiness first",
    description: "The status chip summarizes whether Rori can run work: a model provider, a reporting worker, routing, budget, and anything waiting on you. Select it for the full checklist.",
    target: "system-status",
  },
  {
    eyebrow: "Step 4 · Investigate",
    title: "Each page is an operational workspace",
    description: "Start at Command Center for fleet health, then open a record to inspect authority, evidence, risk, traces, costs, and audit history.",
    target: "workspace",
  },
  {
    eyebrow: "Step 5 · Respond",
    title: "Stop everything when you need to",
    description: "While runs are active, Stop all runs appears here. It cancels every queued, running, or paused run at its next checkpoint and keeps completed results.",
    target: "global-controls",
  },
  {
    eyebrow: "Step 6 · Configure",
    title: "Add model credentials in the encrypted vault",
    description: "Provider secrets are encrypted before PostgreSQL storage and are never returned to the browser. Add, rotate, or revoke them from Credential Vault.",
    bullets: ["OpenAI and Codex keys can power the current worker", "Claude and Gemini adapters can use stored keys when enabled"],
  },
];

function locate(target?: string): DOMRect | null {
  if (!target) return null;
  const element = document.querySelector(`[data-tour="${target}"]`);
  if (!element) return null;
  const rect = element.getBoundingClientRect();
  if (rect.width <= 0 || rect.height <= 0 || rect.bottom < 0 || rect.top > window.innerHeight) return null;
  return rect;
}

export function OnboardingTour({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [step, setStep] = useState(0);
  const [targetRect, setTargetRect] = useState<DOMRect | null>(null);

  useEffect(() => {
    if (!open) return;
    const update = () => setTargetRect(locate(steps[step].target));
    const frame = requestAnimationFrame(update);
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    return () => { cancelAnimationFrame(frame); window.removeEventListener("resize", update); window.removeEventListener("scroll", update, true); };
  }, [open, step]);

  if (!open) return null;
  const current = steps[step];
  const last = step === steps.length - 1;
  const boxWidth = Math.min(420, window.innerWidth - 32);
  let left = (window.innerWidth - boxWidth) / 2;
  let top = Math.max(24, (window.innerHeight - 380) / 2);
  if (targetRect) {
    const rightSpace = window.innerWidth - targetRect.right;
    left = rightSpace >= boxWidth + 32 ? targetRect.right + 16 : Math.min(Math.max(16, targetRect.left), window.innerWidth - boxWidth - 16);
    top = targetRect.top < 100 ? targetRect.bottom + 16 : targetRect.top;
    top = Math.min(Math.max(16, top), window.innerHeight - 390);
  }

  function finish() {
    try { localStorage.setItem("jarvis:onboarding:v1", "complete"); } catch { /* The guide can close even when storage is blocked. */ }
    setStep(0);
    onClose();
  }

  return <div className="fixed inset-0 z-[100]" role="dialog" aria-modal="true" aria-labelledby="tour-title">
    {targetRect ? <div className="pointer-events-none fixed rounded-lg border-2 border-accent shadow-[0_0_0_9999px_rgba(2,6,23,.68),0_0_0_5px_rgba(96,165,250,.22)] transition-all" style={{ left: targetRect.left - 6, top: targetRect.top - 6, width: targetRect.width + 12, height: targetRect.height + 12 }} /> : <div className="fixed inset-0 bg-canvas/70 backdrop-blur-[2px]" />}
    <section className="fixed overflow-hidden rounded-xl border border-line bg-surface shadow-2xl" style={{ left, top, width: boxWidth }}>
      <div className="flex items-center justify-between border-b border-line px-5 py-3">
        <div className="flex items-center gap-2 text-[10px] font-bold uppercase tracking-[.15em] text-accent-text"><BookOpen size={14} />{current.eyebrow}</div>
        <button onClick={finish} className="rounded p-1 text-faint hover:bg-hover hover:text-ink-2" aria-label="Close guide"><X size={16} /></button>
      </div>
      <div className="p-5">
        <h2 id="tour-title" className="text-xl font-semibold tracking-tight text-ink">{current.title}</h2>
        <p className="mt-2 text-sm leading-6 text-ink-2">{current.description}</p>
        {current.bullets && <ul className="mt-4 space-y-2">{current.bullets.map((bullet) => <li key={bullet} className="flex items-start gap-2 text-xs text-ink-2"><span className="mt-0.5 grid size-4 shrink-0 place-items-center rounded-full bg-ok-soft text-ok"><Check size={10} /></span>{bullet}</li>)}</ul>}
        {last && <Link href="/settings/vault" onClick={finish} className="mt-4 flex items-center gap-3 rounded-lg border border-accent-line bg-accent-soft p-3 text-xs text-info hover:bg-accent-soft"><span className="grid size-8 shrink-0 place-items-center rounded-md bg-accent-fill text-white"><KeyRound size={15} /></span><span><b className="block">Open Credential Vault</b>Add your first model-provider key.</span><ArrowRight className="ml-auto" size={15} /></Link>}
      </div>
      <div className="flex items-center gap-3 border-t border-line bg-surface-2 px-5 py-3">
        <button onClick={finish} className="text-xs font-medium text-muted hover:text-ink">Skip tour</button>
        <div className="mx-auto flex gap-1.5" aria-label={`Step ${step + 1} of ${steps.length}`}>{steps.map((_, index) => <span key={index} className={`size-1.5 rounded-full ${index === step ? "bg-accent-fill" : "bg-line-strong"}`} />)}</div>
        {step > 0 && <Button variant="outline" onClick={() => setStep((value) => value - 1)}><ArrowLeft size={13} />Back</Button>}
        <Button onClick={() => last ? finish() : setStep((value) => value + 1)}>{last ? "Finish" : step === 0 ? "Start tour" : "Next"}{!last && <ArrowRight size={13} />}</Button>
      </div>
    </section>
  </div>;
}
