import { NextResponse } from "next/server";

export async function GET() {
  const publicURL = (process.env.RADAR_APP_PUBLIC_URL ?? "http://127.0.0.1:3100").replace(/\/$/, "");
  return NextResponse.redirect(`${publicURL}/radar`, 307);
}
