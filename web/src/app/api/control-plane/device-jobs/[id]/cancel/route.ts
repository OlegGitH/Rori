import { NextResponse } from "next/server";
import { jarvisAPI, JarvisAPIError } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST(_: Request, { params }: { params: Promise<{ id: string }> }) {
	try {
		const { id } = await params;
		const result = await jarvisAPI(`/v1/device-jobs/${encodeURIComponent(id)}/cancel`, { method: "POST" });
		return NextResponse.json(result, { status: 202 });
	} catch (error) {
		const status = error instanceof JarvisAPIError ? error.status : 500;
		return NextResponse.json({ error: error instanceof Error ? error.message : "Cancellation failed" }, { status });
	}
}
