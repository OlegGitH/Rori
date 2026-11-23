import "server-only";
import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";
import { sameOrigin } from "@/lib/same-origin";

/** The backend wraps its JSON error in a status line; show only the reason. */
export function channelErrorMessage(error: unknown): string {
  if (!(error instanceof Error)) return "Notification channels are unavailable";
  const json = error.message.slice(error.message.indexOf("{"));
  try {
    const parsed = JSON.parse(json) as { error?: unknown };
    if (typeof parsed.error === "string" && parsed.error) return parsed.error;
  } catch { /* fall through to the generic text */ }
  return error instanceof RoriAPIError && error.status < 500 ? "The request was refused" : "Notification channels are unavailable";
}

export type ChannelContext = { params: Promise<{ id: string; channel?: string }> };

/** Forwards one channel request to the backend. Writes need a same-origin
 *  browser request and a small body; the backend enforces who may write. */
export async function proxyChannel(request: Request, context: ChannelContext, suffix: "" | "/test", method: "GET" | "POST" | "PATCH" | "DELETE") {
  if (method !== "GET" && !sameOrigin(request)) return NextResponse.json({ error: "Cross-origin request blocked" }, { status: 403 });
  let body: string | undefined;
  if (method === "POST" || method === "PATCH") {
    body = await request.text();
    if (body.length > 8_000) return NextResponse.json({ error: "Request too large" }, { status: 413 });
  }
  try {
    const { id, channel } = await context.params;
    const path = `/v1/projects/${encodeURIComponent(id)}/notification-channels${channel ? `/${encodeURIComponent(channel)}` : ""}${suffix}`;
    const data = await roriAPI<unknown>(path, { method, ...(body !== undefined && body !== "" ? { body } : {}) });
    return NextResponse.json(data, { status: method === "POST" && !channel ? 201 : 200, headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    return NextResponse.json({ error: channelErrorMessage(error) }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
