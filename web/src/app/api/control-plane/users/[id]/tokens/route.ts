import { NextRequest, NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { IssuedUserToken, UserToken } from "@/types/auth";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Token request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}

export async function GET(_: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    return NextResponse.json(await jarvisAPI<UserToken[]>(`/v1/users/${encodeURIComponent(id)}/tokens`));
  } catch (error) { return failure(error); }
}

export async function POST(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const body = await request.text();
    return NextResponse.json(await jarvisAPI<IssuedUserToken>(`/v1/users/${encodeURIComponent(id)}/tokens`, { method: "POST", body }), { status: 201 });
  } catch (error) { return failure(error); }
}
