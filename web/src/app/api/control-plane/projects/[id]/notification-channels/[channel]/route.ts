import { proxyChannel, type ChannelContext } from "@/lib/notification-channel-proxy";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export const PATCH = (request: Request, context: ChannelContext) => proxyChannel(request, context, "", "PATCH");
export const DELETE = (request: Request, context: ChannelContext) => proxyChannel(request, context, "", "DELETE");
