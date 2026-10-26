import { forwardDeviceRequest } from "@/services/device-gateway";

export const runtime = "nodejs";
export async function POST(request: Request) { return forwardDeviceRequest(request, "/v1/device/heartbeat"); }
