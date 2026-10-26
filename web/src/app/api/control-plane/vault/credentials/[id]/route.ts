import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { VaultCredential } from "@/types/vault";

export const runtime = "nodejs";

export async function DELETE(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    return NextResponse.json(await jarvisAPI<VaultCredential>(`/v1/vault/credentials/${encodeURIComponent(id)}`, { method: "DELETE" }));
  } catch (error) {
    return NextResponse.json(
      { error: error instanceof Error ? error.message : "Credential revocation failed" },
      { status: error instanceof JarvisAPIError ? error.status : 503 },
    );
  }
}
