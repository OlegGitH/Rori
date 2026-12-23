"use client";

import Link from "next/link";
import { ArrowRight, CheckCircle2, KeyRound, Laptop, Rocket, type LucideIcon } from "lucide-react";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import { Card } from "@/components/ui/card";
import type { Readiness } from "@/types/readiness";
import { cn } from "@/lib/utils";

interface Step { title: string; detail: string; href: string; action: string; icon: LucideIcon; done: boolean; optional?: boolean }

/** The path from an empty installation to a first result. It disappears once a
 *  provider is configured and a mission exists; the readiness panel takes over. */
export function GettingStarted({ readiness, runs, computers }: { readiness: Readiness | null; runs: number; computers: number }) {
  const user = useConsoleIdentity();
  if (!readiness) return null;
  const provider = readiness.checks.find((check) => check.key === "providers")?.status;
  const configured = provider === "ok" || provider === "attention";
  if (configured && runs > 0) return null;
  const steps: Step[] = [
    { title: "Add a model provider key", detail: user && user.role !== "admin" ? "Rori needs one model provider to think with. Ask an administrator to add and test a key." : "Rori needs one model provider to think with. The key is encrypted; test it with one small request.", href: "/settings/vault", action: "Open the credential vault", icon: KeyRound, done: configured },
    { title: "Launch a mission", detail: "Describe an outcome. Rori plans it, delegates to specialists, has a critic review the work and saves every step.", href: "/missions?launch=1", action: "Write your first mission", icon: Rocket, done: runs > 0 },
    { title: "Connect a computer", detail: "Let agents read files in a workspace you choose. Running commands is a separate, explicit grant, and each one waits for your approval.", href: "/devices", action: "Set up a computer", icon: Laptop, done: computers > 0, optional: true },
  ];
  const next = steps.findIndex((step) => !step.done);
  return <Card role="region" className="mb-4 overflow-hidden" aria-labelledby="getting-started-title">
    <div className="border-b border-line px-5 py-4"><h2 id="getting-started-title" className="text-sm font-semibold text-ink">Get your first result</h2><p className="mt-1 text-xs text-muted">Rori runs AI agents on your own server and asks you before anything risky happens.</p></div>
    <ol className="grid divide-y divide-line md:grid-cols-3 md:divide-x md:divide-y-0">{steps.map(({ title, detail, href, action, icon: Icon, done, optional }, index) => <li key={title} aria-current={index === next ? "step" : undefined} className={cn("flex flex-col p-5", index === next && "bg-accent-soft")}>
      <div className="flex items-center gap-2"><span className={cn("grid size-7 shrink-0 place-items-center rounded-md", done ? "bg-ok-soft text-ok" : index === next ? "bg-accent-fill text-white" : "bg-surface-3 text-ink-2")}>{done ? <CheckCircle2 size={14} aria-hidden /> : <Icon size={14} aria-hidden />}</span><h3 className="text-sm font-semibold text-ink">{index + 1}. {title}</h3><span className="ml-auto text-xs text-muted">{done ? "Done" : optional ? "Optional" : ""}</span></div>
      <p className="mb-3 mt-2 text-xs leading-5 text-ink-2">{detail}</p>
      <Link href={href} className="mt-auto inline-flex items-center gap-1 text-xs font-semibold text-accent-text hover:underline">{action}<ArrowRight size={12} aria-hidden /></Link>
    </li>)}</ol>
  </Card>;
}
