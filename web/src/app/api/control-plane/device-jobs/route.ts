import { randomUUID } from "node:crypto";
import { NextRequest, NextResponse } from "next/server";
import type { BackendDeviceJobSubmission } from "@/services/backend-types";
import { jarvisAPI, JarvisAPIError } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST(request: NextRequest) {
	try {
		const body = await request.json();
		const result = await jarvisAPI<BackendDeviceJobSubmission>("/v1/device-jobs", {
			method: "POST", body: JSON.stringify(body), headers: { "Idempotency-Key": randomUUID() },
		});
		return NextResponse.json(result, { status: 202 });
	} catch (error) {
		const status = error instanceof JarvisAPIError ? error.status : 500;
		return NextResponse.json({ error: error instanceof Error ? error.message : "Device job submission failed" }, { status });
	}
}
