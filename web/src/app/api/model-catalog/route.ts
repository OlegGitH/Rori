import { NextRequest, NextResponse } from "next/server";
import { normalizeModelCatalog } from "@/services/model-catalog";

const endpoints = {
  openrouter: "https://openrouter.ai/api/v1/models",
  huggingface: "https://router.huggingface.co/v1/models",
} as const;

export async function GET(request: NextRequest) {
  const provider = request.nextUrl.searchParams.get("provider") ?? "openrouter";
  if (provider !== "openrouter" && provider !== "huggingface") {
    return NextResponse.json({ error: "Unsupported model catalog" }, { status: 400 });
  }
  const query = (request.nextUrl.searchParams.get("query") ?? "").slice(0, 100);
  try {
    const response = await fetch(endpoints[provider], {
      headers: { Accept: "application/json", "User-Agent": "Rori-model-catalog/1.0" },
      next: { revalidate: 600 },
      signal: AbortSignal.timeout(8_000),
    });
    if (!response.ok) throw new Error(`catalog returned ${response.status}`);
    const body = await response.text();
    if (body.length > 8 * 1024 * 1024) throw new Error("catalog response is too large");
    return NextResponse.json({ provider, fetchedAt: new Date().toISOString(), models: normalizeModelCatalog(provider, JSON.parse(body), query) });
  } catch (cause) {
    const message = cause instanceof Error ? cause.message : "catalog lookup failed";
    return NextResponse.json({ error: message }, { status: 502 });
  }
}
