import { proxyChannel, type ChannelContext } from "@/lib/notification-channel-proxy";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export const GET = (request: Request, context: ChannelContext) => proxyChannel(request, context, "", "GET");
export const POST = (request: Request, context: ChannelContext) => proxyChannel(request, context, "", "POST");
