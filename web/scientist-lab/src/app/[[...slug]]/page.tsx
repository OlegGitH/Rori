import Link from "next/link";
import {redirect} from "next/navigation";
import {backend,projectID} from "@lab/lib/backend";
import {Lab} from "@lab/components/lab";
import type {Board} from "@lab/types";
export const dynamic="force-dynamic";
export default async function Page(){let board:Board|undefined;let role="viewer",unauthorized=false;
try{const [data,auth]=await Promise.all([backend(`/v1/projects/${projectID()}/science`),backend("/v1/auth/me")]);unauthorized=data.status===401||auth.status===401;if(data.ok&&auth.ok){board=await data.json();role=(await auth.json()).role;}}catch{}
if(unauthorized)redirect("/login");if(!board)return <main className="login-shell"><p className="eyebrow">CITIZEN SCIENTIST LAB</p><h1>Research workspace unavailable</h1><p>Check your project access and the Rori backend. Saved research remains in PostgreSQL.</p><Link href="/login">Sign in again</Link></main>;
return <Lab initial={board} canMutate={role==="operator"||role==="admin"} controlURL={process.env.JARVIS_CONTROL_URL??"http://127.0.0.1:3000"} projectID={projectID()}/>;}
