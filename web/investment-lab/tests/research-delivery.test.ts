import { afterEach, describe, expect, it, vi } from "vitest";
import { HTTPMarketService } from "../src/services/market";
const instrument = { symbol: "FIXTURE", exchange: "TEST", region: "US", kind: "stock", name: "Synthetic fixture" } as const;
const context = { configID: "config-v1", snapshotID: "snapshot-v1", strategySetupID: "setup-v1" };
const run = { id: "existing-run", status: "queued", answer: "", error: "", workflow_id: "existing-workflow" };
const keys = (fetcher: ReturnType<typeof vi.fn>) => fetcher.mock.calls.map(([, init]) => init.headers["Idempotency-Key"]);

describe("instrument research delivery", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("reconnects after an accepted response is lost without scheduling paid work twice", async () => {
    // Model the backend's key-based delivery. Work is committed before the
    // first response is lost, so only a repeated key can reconnect safely.
    const deliveries = new Map<string, typeof run>(); let attempts = 0;
    const fetcher = vi.fn(async (_url: string, init: RequestInit) => {
      const key = (init.headers as Record<string, string>)["Idempotency-Key"];
      if (!deliveries.has(key)) deliveries.set(key, run);
      if (++attempts === 1) throw new TypeError("Connection lost after commit");
      return Response.json({ run: deliveries.get(key) });
    });
    vi.stubGlobal("fetch", fetcher); const service = new HTTPMarketService();
    await expect(service.research(instrument, context)).rejects.toThrow("Connection lost");
    expect(await service.research(instrument, { ...context })).toEqual(run);
    expect(new Set(keys(fetcher)).size).toBe(1); expect(deliveries.size).toBe(1);
    expect(JSON.parse(fetcher.mock.calls[0][1].body as string)).toEqual({ symbol: "FIXTURE", exchange: "TEST" });
  });
  it("retains a request through HTTP failure and malformed acknowledgement", async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(Response.json({ error: "Unavailable" }, { status: 503 }))
      .mockResolvedValueOnce(Response.json({ accepted: true })).mockResolvedValueOnce(Response.json({ run }));
    vi.stubGlobal("fetch", fetcher); const service = new HTTPMarketService();
    await expect(service.research(instrument, context)).rejects.toThrow("Unavailable");
    await expect(service.research(instrument, context)).rejects.toThrow("could not be confirmed");
    await service.research(instrument, context);
    expect(new Set(keys(fetcher)).size).toBe(1);
  });
  it("uses a new key for deliberate work after acknowledgement", async () => {
    const fetcher = vi.fn().mockImplementation(async () => Response.json({ run }));
    vi.stubGlobal("fetch", fetcher); const service = new HTTPMarketService();
    await service.research(instrument, context); await service.research(instrument, context);
    expect(keys(fetcher)[0]).not.toBe(keys(fetcher)[1]);
  });
  it.each(["configID", "snapshotID", "strategySetupID"] as const)("isolates corrected %s while preserving the original uncertain request", async (field) => {
    const fetcher = vi.fn().mockRejectedValue(new TypeError("Lost response"));
    vi.stubGlobal("fetch", fetcher); const service = new HTTPMarketService();
    await service.research(instrument, context).catch(() => {});
    await service.research(instrument, { ...context, [field]: "corrected-v2" }).catch(() => {});
    await service.research(instrument, context).catch(() => {});
    const sent = keys(fetcher); expect(sent[0]).not.toBe(sent[1]); expect(sent[2]).toBe(sent[0]);
  });
  it("keeps separate exchanges independent", async () => {
    const fetcher = vi.fn().mockRejectedValue(new TypeError("Lost response")); vi.stubGlobal("fetch", fetcher);
    const service = new HTTPMarketService();
    await service.research(instrument, context).catch(() => {});
    await service.research({ ...instrument, exchange: "OTHER" }, context).catch(() => {});
    await service.research(instrument, context).catch(() => {});
    const sent = keys(fetcher); expect(sent[0]).not.toBe(sent[1]); expect(sent[2]).toBe(sent[0]);
  });
  it("reconnects after a same-tab reload and clears storage only after acknowledgement", async () => {
    const saved = new Map<string, string>();
    const storage = { getItem: (key: string) => saved.get(key) ?? null, setItem: (key: string, value: string) => { saved.set(key, value); }, removeItem: (key: string) => { saved.delete(key); } };
    const fetcher = vi.fn().mockRejectedValueOnce(new TypeError("Lost response")).mockResolvedValueOnce(Response.json({ run }));
    vi.stubGlobal("fetch", fetcher);
    await new HTTPMarketService(storage).research(instrument, context).catch(() => {});
    expect(saved.size).toBe(1);
    expect([...saved.values()][0]).toBe(keys(fetcher)[0]);
    await new HTTPMarketService(storage).research(instrument, context);
    expect(new Set(keys(fetcher)).size).toBe(1); expect(saved.size).toBe(0);
  });
  it("retains in-memory delivery when browser storage is denied", async () => {
    const blocked = () => { throw new Error("Storage denied"); };
    const fetcher = vi.fn().mockRejectedValueOnce(new TypeError("Lost response")).mockResolvedValueOnce(Response.json({ run }));
    vi.stubGlobal("fetch", fetcher); const service = new HTTPMarketService({ getItem: blocked, setItem: blocked, removeItem: blocked });
    await service.research(instrument, context).catch(() => {}); await service.research(instrument, context);
    expect(new Set(keys(fetcher)).size).toBe(1);
  });

});
