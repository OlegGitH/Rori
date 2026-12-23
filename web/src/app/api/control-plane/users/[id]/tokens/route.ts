import { NextRequest, NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";
import type { IssuedUserToken, UserToken } from "@/types/auth";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Token request failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
}

export async function GET(_: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    return NextResponse.json(await roriAPI<UserToken[]>(`/v1/users/${encodeURIComponent(id)}/tokens`));
  } catch (error) { return failure(error); }
}

export async function POST(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const body = await request.text();
    return NextResponse.json(await roriAPI<IssuedUserToken>(`/v1/users/${encodeURIComponent(id)}/tokens`, { method: "POST", body }), { status: 201 });
  } catch (error) { return failure(error); }
}
