import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
vi.mock("@/services/server-api", () => ({
  jarvisAPI: vi.fn(),
  JarvisAPIError: class extends Error { constructor(public status: number, message: string) { super(message); } },
}));

import { GET } from "@/app/api/control-plane/snapshot/route";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

describe("snapshot proxy failures", () => {
  afterEach(() => vi.clearAllMocks());

  it.each([401, 403, 429])("preserves upstream status %s instead of reporting an outage", async (status) => {
    vi.mocked(jarvisAPI).mockRejectedValue(new JarvisAPIError(status, "Upstream refused the request"));
    const response = await GET();
    expect(response.status).toBe(status);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(await response.json()).toEqual({ error: "Upstream refused the request" });
  });

  it("reports an infrastructure failure as unavailable", async () => {
    vi.mocked(jarvisAPI).mockRejectedValue(new Error("Connection refused"));
    expect((await GET()).status).toBe(503);
  });
});
