export const RADAR_AUTH_COOKIE = "radar_access";

export type RadarAuthUser = {
  id: string;
  name: string;
  email: string;
  role: "admin" | "operator" | "viewer";
  status: "active" | "suspended";
  created_at: string;
};
