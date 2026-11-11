import {NextResponse} from "next/server";
import {roriAPI,RoriAPIError} from "@/services/server-api";
export async function GET(request:Request){const source=new URL(request.url).searchParams;const query=new URLSearchParams([...source].filter(([key])=>["limit","before","project_id","run_id","type","notifications","unread"].includes(key)));try{return NextResponse.json(await roriAPI(`/v1/event-feed?${query}`),{headers:{"Cache-Control":"private, no-store"}})}catch(e){return NextResponse.json({error:"Event history unavailable. Retry shortly."},{status:e instanceof RoriAPIError?e.status:503})}}
