import { NextResponse } from "next/server";

export async function GET() {
  const publicURL = (process.env.MISSION_CONTROL_PUBLIC_URL ?? "http://127.0.0.1:3000").replace(/\/$/, "");
  return NextResponse.redirect(`${publicURL}/dashboard`, 307);
}
