import { NextResponse } from "next/server";
import { RoriAPIError } from "@/services/server-api";
export function workFailure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Work request failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
}
