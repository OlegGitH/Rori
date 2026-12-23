import { forwardDeviceRequest } from "@/services/device-gateway";

export const runtime = "nodejs";
export async function GET(request: Request, { params }: { params: Promise<{ os: string; arch: string }> }) {
  const { os, arch } = await params;
  return forwardDeviceRequest(request, `/v1/device/binaries/${encodeURIComponent(os)}/${encodeURIComponent(arch)}`);
}
