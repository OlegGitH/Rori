import { switchToOrganization } from "@workos-inc/authkit-nextjs";
import { NextResponse } from "next/server";

export async function POST(request: Request) {
  if (!process.env.WORKOS_CLIENT_ID) return NextResponse.json({ error: "Organization switching requires WorkOS" }, { status: 409 });
  const body = await request.json().catch(() => ({})) as { organizationId?: string };
  if (!body.organizationId || body.organizationId.length > 128) return NextResponse.json({ error: "Invalid organization" }, { status: 400 });
  await switchToOrganization(body.organizationId);
  return NextResponse.json({ status: "switched" });
}
