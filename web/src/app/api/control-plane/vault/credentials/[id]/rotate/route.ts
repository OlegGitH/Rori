import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { VaultCredential } from "@/types/vault";

export const runtime = "nodejs";

export async function POST(request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const body = await request.text();
    if (body.length > 32_768) return NextResponse.json({ error: "Credential request is too large" }, { status: 413 });
    const { id } = await params;
    return NextResponse.json(await jarvisAPI<VaultCredential>(`/v1/vault/credentials/${encodeURIComponent(id)}/rotate`, { method: "POST", body }));
  } catch (error) {
    return NextResponse.json(
      { error: error instanceof Error ? error.message : "Credential rotation failed" },
      { status: error instanceof JarvisAPIError ? error.status : 503 },
    );
  }
}
