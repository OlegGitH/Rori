import { NextResponse } from "next/server";
import { version } from "../../../../package.json";

export async function GET() {
  return NextResponse.json({ status: "ok", application: "world-future-radar", version }, { headers: { "Cache-Control": "no-store" } });
}
