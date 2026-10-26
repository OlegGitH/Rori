import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { VaultCredential } from "@/types/vault";

export const runtime = "nodejs";

function failure(error: unknown) {
  return NextResponse.json(
    { error: error instanceof Error ? error.message : "Credential vault request failed" },
    { status: error instanceof JarvisAPIError ? error.status : 503 },
  );
}

export async function GET() {
  try {
    return NextResponse.json(await jarvisAPI<VaultCredential[]>("/v1/vault/credentials"));
  } catch (error) {
    return failure(error);
  }
}

export async function POST(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 32_768) return NextResponse.json({ error: "Credential request is too large" }, { status: 413 });
    return NextResponse.json(await jarvisAPI<VaultCredential>("/v1/vault/credentials", { method: "POST", body }), { status: 201 });
  } catch (error) {
    return failure(error);
  }
}
