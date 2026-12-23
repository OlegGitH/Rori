"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Command, KeyRound, LockKeyhole, ShieldCheck } from "lucide-react";

export default function LoginPage() {
  const router = useRouter();
  const [token, setToken] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [methods, setMethods] = useState({ workos: false, localTokens: true, shortToken: false });
  useEffect(() => {
    void fetch("/api/auth/config", { cache: "no-store" }).then((response) => response.json()).then(setMethods);
  }, []);
  async function submit(event: FormEvent) {
    event.preventDefault();
    setLoading(true);
    setError("");
    try {
      const response = await fetch("/api/auth/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
      const body = await response.json() as { error?: string };
      if (!response.ok) throw new Error(body.error ?? "Sign in failed");
      const requested = new URLSearchParams(window.location.search).get("returnTo") ?? "/dashboard";
      router.replace(requested.startsWith("/") && !requested.startsWith("//") ? requested : "/dashboard");
      router.refresh();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Sign in failed");
    } finally {
      setLoading(false);
    }
  }
  return <main className="grid min-h-screen place-items-center bg-surface-2 p-6">
    <div className="w-full max-w-md overflow-hidden rounded-xl border border-line bg-surface shadow-2xl">
      <div className="border-b border-line bg-surface-2 px-7 py-6">
        <div className="mb-5 flex items-center gap-3"><span className="grid size-10 place-items-center rounded-lg bg-accent-fill text-white"><Command size={20} /></span><div><b className="block tracking-wide text-ink">Rori</b><span className="text-[10px] font-semibold uppercase tracking-[.18em] text-muted">Secure Control Plane</span></div></div>
        <h1 className="text-xl font-semibold text-ink">Sign in to Mission Control</h1>
        <p className="mt-1 text-xs leading-5 text-muted">{methods.workos ? "Authenticate with your organization. MFA is required for hosted beta access." : "Use your local password or personal access token to continue."}</p>
      </div>
      <div className="space-y-5 p-7">
        {methods.workos && <Link href="/auth/sign-in?returnTo=%2Fdashboard" className="flex h-11 w-full items-center justify-center gap-2 rounded-md bg-accent-fill text-xs font-semibold text-white hover:bg-accent-fill-hover"><ShieldCheck size={16} />Continue with secure sign-in</Link>}
        {methods.workos && methods.localTokens && <div className="flex items-center gap-3 text-[10px] uppercase tracking-wider text-faint"><span className="h-px flex-1 bg-surface-3" />Development access<span className="h-px flex-1 bg-surface-3" /></div>}
        {methods.localTokens && <form onSubmit={submit} className="space-y-5">
        <label className="block text-xs font-semibold text-ink-2">{methods.shortToken ? "Temporary local password" : "Personal access token"}<div className="relative mt-2"><KeyRound className="absolute left-3 top-3 text-faint" size={15} /><input autoFocus type="password" autoComplete="current-password" required minLength={4} value={token} onChange={(event) => setToken(event.target.value)} className="h-10 w-full rounded-md border border-line-strong pl-9 pr-3 font-mono text-xs outline-none focus:border-accent focus:ring-2 focus:ring-accent/30" placeholder={methods.shortToken ? "Enter local password" : "jv_pat_…"} /></div></label>
        {methods.shortToken && <p className="-mt-3 text-[10px] text-warn">Development access only. Enter the temporary password configured for this machine. Your browser session lasts 12 hours; the local password does not expire.</p>}
        {error && <div role="alert" className="rounded-md border border-bad-line bg-bad-soft px-3 py-2 text-xs text-bad">{error}</div>}
        <button disabled={loading} className="flex h-10 w-full items-center justify-center gap-2 rounded-md bg-accent-fill text-xs font-semibold text-white hover:bg-accent-fill-hover disabled:opacity-60"><LockKeyhole size={15} />{loading ? "Verifying…" : "Sign in"}</button>
        <div className="flex gap-2 rounded-md border border-ok-line bg-ok-soft p-3 text-[10px] leading-4 text-ok"><ShieldCheck className="mt-0.5 shrink-0" size={14} /><span>The token is stored in a secure, HTTP-only browser cookie and is never available to client-side JavaScript.</span></div>
        <p className="text-center text-[10px] leading-4 text-muted">Local token sign-in is disabled automatically in production.</p>
        </form>}
      </div>
    </div>
  </main>;
}
