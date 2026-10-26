import { forwardDeviceRequest } from "@/services/device-gateway";

export const runtime = "nodejs";
export async function GET(request: Request) { return forwardDeviceRequest(request, "/v1/device/jobs/next"); }
