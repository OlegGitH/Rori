import { forwardDeviceRequest } from "@/services/device-gateway";

export const runtime = "nodejs";
export async function POST(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return forwardDeviceRequest(request, `/v1/device/jobs/${encodeURIComponent(id)}/receipt`);
}
