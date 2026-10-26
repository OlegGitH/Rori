import "server-only";

const baseURL = () => (process.env.JARVIS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

const forwardedHeaders = [
  "content-type", "x-jarvis-device", "x-jarvis-timestamp", "x-jarvis-nonce", "x-jarvis-signature",
  "x-jarvis-enrollment", "x-jarvis-enrollment-code",
];

export async function forwardDeviceRequest(request: Request, path: string): Promise<Response> {
  const headers = new Headers();
  for (const name of forwardedHeaders) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
  const response = await fetch(`${baseURL()}${path}`, { method: request.method, headers, body, cache: "no-store", signal: AbortSignal.timeout(60_000) });
  const outgoing = new Headers({ "Cache-Control": "no-store" });
  for (const name of ["content-type", "content-length", "content-disposition"]) {
    const value = response.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  return new Response(response.body, { status: response.status, headers: outgoing });
}
