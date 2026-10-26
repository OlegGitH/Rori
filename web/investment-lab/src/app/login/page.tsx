"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowUpRight, ShieldCheck } from "lucide-react";
export default function Login() {
  const router = useRouter();
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  return <main className="login-shell"><span className="brand"><span className="brand-icon"><ArrowUpRight size={20} /></span>INVESTMENT IDEA LAB</span>
    <p className="eyebrow">Private research workspace</p><h1>Give every idea<br />a reason to exist.</h1>
    <p>Sign in with your organization’s Rori personal access token. Your research stays within that organization.</p>
    <form onSubmit={async (event) => { event.preventDefault(); setBusy(true); setError(""); const token = new FormData(event.currentTarget).get("token");
      try { const response = await fetch("/api/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
        if (!response.ok) { setError((await response.json()).error); return; } router.replace("/"); router.refresh();
      } catch { setError("Connection failed. Try again."); } finally { setBusy(false); }
    }}><label>Personal access token<input name="token" type="password" required maxLength={2048} autoComplete="current-password" /></label>
      {error && <p role="alert" className="error">{error}</p>}<button className="primary" disabled={busy}>{busy ? "Checking access…" : "Open workspace"}<ArrowUpRight size={16} /></button></form>
    <p className="fine-print"><ShieldCheck size={16} /> Stored in an HTTP-only cookie. Research access does not grant trading authority.</p>
  </main>;
}
