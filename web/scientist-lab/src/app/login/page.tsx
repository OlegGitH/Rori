"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowUpRight, ShieldCheck } from "lucide-react";
export default function Login() {
  const router = useRouter();
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  return <main className="login-shell"><span className="brand"><span className="brand-icon"><ArrowUpRight size={20} /></span>CITIZEN SCIENTIST LAB</span>
    <p className="eyebrow">A private computational research lab</p><h1>Curiosity becomes<br />a research program.</h1>
    <p>Sign in with your organization’s Rori personal access token. Use the same local password or token as Rori. Your research stays private.</p>
    <form onSubmit={async (event) => { event.preventDefault(); setBusy(true); setError(""); const token = new FormData(event.currentTarget).get("token");
      try { const response = await fetch("/api/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
        if (!response.ok) { setError((await response.json()).error); return; } router.replace("/"); router.refresh();
      } catch { setError("Connection failed. Try again."); } finally { setBusy(false); }
    }}><label>Password or access token<input name="token" type="password" required maxLength={2048} autoComplete="current-password" /></label>
      {error && <p role="alert" className="error">{error}</p>}<button className="primary" disabled={busy}>{busy ? "Checking access…" : "Open workspace"}<ArrowUpRight size={16} /></button></form>
    <p className="fine-print"><ShieldCheck size={16} /> Stored in an HTTP-only cookie. Versioned methods. Traceable evidence. Reproducible research.</p>
  </main>;
}
