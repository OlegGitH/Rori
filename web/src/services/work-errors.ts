import { NextResponse } from "next/server";
import { JarvisAPIError } from "@/services/server-api";
export function workFailure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Work request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}
