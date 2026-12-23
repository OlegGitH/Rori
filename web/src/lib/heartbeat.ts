/** Connectivity evidence only; never proof of permissions or tool capability. */
export function hasFreshHeartbeat(value: string | null | undefined, now: number, windowMs = 90_000) {
  if (!value || !Number.isFinite(now)) return false;
  const seen = Date.parse(value);
  return Number.isFinite(seen) && seen <= now && now - seen < windowMs;
}
