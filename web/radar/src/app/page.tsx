import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import Link from "next/link";
import { RADAR_AUTH_COOKIE } from "@radar/lib/auth";
import { websiteRequiresAuth } from "../../../shared/project-site-access";
export const dynamic="force-dynamic";
export default async function HomePage(){
 if((await cookies()).has(RADAR_AUTH_COOKIE))redirect("/radar");
 let required=true;
 try{required=await websiteRequiresAuth(process.env.JARVIS_API_URL??"http://127.0.0.1:8080",process.env.RADAR_PROJECT_ID??"")}
 catch{return <main className="mx-auto max-w-2xl p-10"><h1>Website access unavailable</h1><p>Try again when Rori is available.</p></main>}
 if(required)redirect("/login");
 return <main className="mx-auto max-w-4xl px-6 py-20"><p className="text-sm font-semibold uppercase tracking-widest text-[#59695b]">WORLD FUTURE RADAR · PUBLIC WEBSITE</p><h1 className="mt-5 text-4xl font-semibold leading-tight text-[#2a2824] sm:text-6xl">Understand what changes.<br/>And why it matters.</h1><p className="mt-6 max-w-2xl text-lg leading-8 text-[#6f6961]">A strategic intelligence workspace for technology, science, economics, energy and the world ahead. Connect developments to evidence, explain their impact and distinguish observed facts from forecasts.</p><div className="mt-10 grid gap-4 sm:grid-cols-3">{[["Science & discovery","Research breakthroughs, physical science and emerging technologies."],["Global developments","Economics, security, health, climate and energy."],["Evidence & uncertainty","References, consequences, analysis and explicit unknowns."]].map(([title,description])=><section key={title} className="rounded-xl border border-[#ddd5c9] bg-[#fcfaf5] p-5"><h2 className="font-semibold text-[#2a2824]">{title}</h2><p className="mt-2 text-sm leading-6 text-[#6f6961]">{description}</p></section>)}</div><Link prefetch={false} href="/login" className="mt-10 inline-flex rounded-lg bg-[#59695b] px-5 py-3 font-semibold text-white">Sign in to the intelligence workspace →</Link><p className="mt-4 text-sm text-[#6f6961]">Saved news, reports, analysis and refresh actions remain private. This public introduction is controlled by the project’s access switch in Rori.</p></main>;
}
