export class RadarClientError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function radarRead<T>(path: string): Promise<T> {
  if (!path.startsWith("/") && !path.startsWith("?")) throw new Error("Radar API path must be relative");
  const response = await fetch(`/api/radar${path}`, { cache: "no-store" });
  const body = await response.json() as T & { error?: string };
  if (!response.ok) throw new RadarClientError(response.status, body.error ?? `Radar request failed (${response.status})`);
  return body;
}

export async function radarWrite<T>(path: string, body: unknown = {}): Promise<T> {
  if (!path.startsWith("/")) throw new Error("Radar API path must be relative");
  const response = await fetch(`/api/radar${path}`, {
    method: "POST",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const result = await response.json() as T & { error?: string };
  if (!response.ok) throw new RadarClientError(response.status, result.error ?? `Radar request failed (${response.status})`);
  return result;
}
