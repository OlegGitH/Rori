import { handleAuth } from "@workos-inc/authkit-nextjs";

export const GET = handleAuth({ returnPathname: "/dashboard", baseURL: process.env.MISSION_CONTROL_PUBLIC_URL });
