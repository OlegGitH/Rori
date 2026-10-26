import { brokerProxy } from "@lab/lib/broker-proxy";
export async function POST(request:Request,{params}:{params:Promise<{segments:string[]}>}){return brokerProxy(request,(await params).segments)}
