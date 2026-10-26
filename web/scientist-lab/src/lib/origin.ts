export function sameOrigin(request: Request) {
  const origin = request.headers.get("origin");
  if (!origin) return false;
  try {
    const parsed = new URL(origin);
    // Next can construct request.url using an internal localhost hostname.
    // The Host header preserves the browser's actual authority.
    return (parsed.protocol === "https:" || parsed.protocol === "http:") && parsed.origin === origin &&
      parsed.host === (request.headers.get("host") ?? new URL(request.url).host);
  } catch { return false; }
}
