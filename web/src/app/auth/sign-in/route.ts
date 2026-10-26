import { getSignInUrl } from "@workos-inc/authkit-nextjs";
import { redirect } from "next/navigation";

export async function GET(request: Request) {
  const returnTo = new URL(request.url).searchParams.get("returnTo");
  const safeReturn = returnTo?.startsWith("/") && !returnTo.startsWith("//") ? returnTo : "/dashboard";
  redirect(await getSignInUrl({ returnTo: safeReturn }));
}
