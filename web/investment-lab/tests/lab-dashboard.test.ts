import { describe, expect, it } from "vitest";
import { labDashboard } from "../src/services/lab-dashboard";
import type { MarketWorkspace } from "../src/types/market";

const instrument = (symbol: string, region: "US" | "Europe") => ({ symbol, exchange: "X", name: symbol, region, kind: "stock" as const });
const workspace = (patch: Partial<MarketWorkspace> = {}) => ({
  config: { id: "c", ref: "CFG", provider: "twelvedata", credential_id: "", strategy_id: "", model: "", watchlist: [instrument("AAPL", "US"), instrument("MSFT", "US"), instrument("SAP", "Europe")], created_at: "" },
  strategies: [{ id: "trend", name: "Trend", family: "Trend", status: "observable", logic: "", requirements: "", risk: "" }, { id: "custom", name: "Custom", family: "Custom", status: "needs_rules", logic: "", requirements: "", risk: "" }],
  snapshots: [], news: { id: "n", ref: "N", retrieved_at: "", feeds: [], items: [{ id: "a" }, { id: "b" }, { id: "c" }] }, impacts: [], models: [], execution_mode: "research_only", credentials: [],
  ...patch,
}) as unknown as MarketWorkspace;
const tile = (data: MarketWorkspace, key: string) => labDashboard(data).find((t) => t.key === key)!;

describe("research desk dashboard", () => {
  it("leads with the missing market-data connection and links to its setup", () => {
    const market = tile(workspace(), "market");
    expect([market.value, market.attention, market.action?.href]).toEqual(["Not connected", true, "#connections"]);
  });

  it("reports the newest saved price date once data exists", () => {
    const snapshots = [{ series: { retrieved_at: "2026-10-20T10:00:00Z" } }, { series: { retrieved_at: "2026-10-24T09:00:00Z" } }];
    const market = tile(workspace({ config: { ...workspace().config, credential_id: "key" }, snapshots } as Partial<MarketWorkspace>), "market");
    expect([market.value, market.caption, market.attention]).toEqual(["2026-10-24", "Latest saved daily prices · 2 observations", false]);
  });

  it("splits the watchlist by region and never claims a backtest", () => {
    expect(tile(workspace(), "watchlist").caption).toBe("US 2 · Europe 1");
    expect(tile(workspace(), "strategies")).toMatchObject({ value: "0 of 2", caption: "1 with exact rules · no backtest engine connected" });
  });

  it("counts only reviewed, completed impact runs for saved news", () => {
    const impacts = [
      { status: "completed", reviewed: true, items: [{ news_id: "a" }, { news_id: "gone" }] },
      { status: "completed", reviewed: false, items: [{ news_id: "b" }] },
      { status: "running", reviewed: true, items: [{ news_id: "c" }] },
    ];
    expect(tile(workspace({ impacts } as unknown as Partial<MarketWorkspace>), "news").value).toBe("1 of 3");
  });
});
