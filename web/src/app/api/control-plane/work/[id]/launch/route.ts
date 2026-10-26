import { NextResponse } from "next/server";
import { jarvisAPI } from "@/services/server-api";
import { workFailure } from "@/services/work-errors";

export async function POST(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    if (!/^[a-f0-9]{32}$/.test(id)) return NextResponse.json({ error: "Invalid work ID" }, { status: 400 });
    return NextResponse.json(await jarvisAPI("/v1/runs", { method: "POST", headers: { "Idempotency-Key": `work-launch/${id}` }, body: JSON.stringify({ work_id: id }) }), { status: 202 });
  } catch (error) { return workFailure(error); }
}
