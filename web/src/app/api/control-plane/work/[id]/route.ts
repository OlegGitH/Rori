import { NextResponse } from "next/server";
import { jarvisAPI } from "@/services/server-api";
import { workFailure } from "@/services/work-errors";

export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  try { const { id } = await params; return NextResponse.json(await jarvisAPI(`/v1/work-items/${encodeURIComponent(id)}`)); }
  catch (error) { return workFailure(error); }
}
