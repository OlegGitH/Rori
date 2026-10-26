import { NextRequest, NextResponse } from "next/server";
import { jarvisAPI, JarvisAPIError } from "@/services/server-api";

export const runtime = "nodejs";

export async function PATCH(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
	try {
		const { id } = await params;
		const body = await request.json();
		const result = await jarvisAPI(`/v1/devices/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(body) });
		return NextResponse.json(result);
	} catch (error) {
		const status = error instanceof JarvisAPIError ? error.status : 500;
		return NextResponse.json({ error: error instanceof Error ? error.message : "Device update failed" }, { status });
	}
}
