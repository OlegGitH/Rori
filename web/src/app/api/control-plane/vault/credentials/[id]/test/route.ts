import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { VaultCredentialTestResult } from "@/types/vault";

export const runtime = "nodejs";

export async function POST(request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const body = await request.text();
    if (body.length > 2_048) return NextResponse.json({ error: "Credential test request is too large" }, { status: 413 });
    const { id } = await params;
    return NextResponse.json(await jarvisAPI<VaultCredentialTestResult>(`/v1/vault/credentials/${encodeURIComponent(id)}/test`, {
      method: "POST", body, signal: AbortSignal.timeout(20_000),
    }));
  } catch (error) {
    return NextResponse.json(
      { error: error instanceof Error ? error.message : "Credential test failed" },
      { status: error instanceof JarvisAPIError ? error.status : 503 },
    );
  }
}
