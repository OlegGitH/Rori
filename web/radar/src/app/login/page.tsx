"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { Globe2, KeyRound, LockKeyhole, ShieldCheck } from "lucide-react";

export default function LoginPage() {
  const router = useRouter();
  const [token, setToken] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  async function submit(event: FormEvent) {
    event.preventDefault();
    setLoading(true);
    setError("");
    try {
      const response = await fetch("/api/auth/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
      const body = await response.json() as { error?: string };
      if (!response.ok) throw new Error(body.error ?? "Sign in failed");
      const requested = new URLSearchParams(window.location.search).get("returnTo") ?? "/radar";
      router.replace(requested.startsWith("/") && !requested.startsWith("//") ? requested : "/radar");
      router.refresh();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Sign in failed");
    } finally {
      setLoading(false);
    }
  }
  return <main className="radar-login grid min-h-screen place-items-center bg-[#f5f1e8] p-6">
    <div className="w-full max-w-md overflow-hidden rounded-xl border border-[#ddd5c9] bg-white shadow-[0_20px_60px_rgba(78,61,42,.12)]">
      <div className="border-b border-slate-200 bg-slate-50 px-7 py-6">
        <div className="mb-5 flex items-center gap-3"><span className="grid size-10 place-items-center rounded-lg bg-[#59695b] text-[#fcfaf5]"><Globe2 size={20} /></span><div><b className="block tracking-wide text-slate-900">WORLD FUTURE RADAR</b><span className="text-[10px] font-semibold uppercase tracking-[.18em] text-slate-500">Evidence-linked intelligence</span></div></div>
        <h1 className="text-xl font-semibold text-slate-950">Sign in to Radar</h1>
        <p className="mt-1 text-xs leading-5 text-slate-500">Use the same personal access token as Rori Mission Control.</p>
      </div>
      <form onSubmit={submit} className="space-y-5 p-7">
        <label className="block text-xs font-semibold text-slate-700">Personal access token<div className="relative mt-2"><KeyRound className="absolute left-3 top-3 text-slate-400" size={15} /><input autoFocus type="password" autoComplete="current-password" required minLength={4} value={token} onChange={(event) => setToken(event.target.value)} className="h-10 w-full rounded-md border border-slate-300 pl-9 pr-3 font-mono text-xs outline-none focus:border-orange-500 focus:ring-2 focus:ring-orange-900" placeholder="jrv_…" /></div></label>
        {error && <div role="alert" className="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700">{error}</div>}
        <button disabled={loading} className="flex h-10 w-full items-center justify-center gap-2 rounded-md bg-[#59695b] text-xs font-semibold text-[#fcfaf5] hover:bg-[#485748] disabled:opacity-60"><LockKeyhole size={15} />{loading ? "Verifying…" : "Sign in"}</button>
        <div className="flex gap-2 rounded-md border border-emerald-100 bg-emerald-50 p-3 text-[10px] leading-4 text-emerald-800"><ShieldCheck className="mt-0.5 shrink-0" size={14} /><span>The token stays in a secure HTTP-only cookie and is never exposed to client-side JavaScript.</span></div>
      </form>
    </div>
  </main>;
}
