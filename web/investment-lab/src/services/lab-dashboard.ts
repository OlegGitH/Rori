import type { MarketWorkspace } from "@lab/types/market";
import { validationLadder } from "@lab/services/strategy-validation";

export type DashboardTile = { key: string; label: string; value: string; caption: string; attention: boolean; action?: { label: string; href: string } };

const day = (iso: string) => new Date(iso).toISOString().slice(0, 10);

// The research desk answers four questions: can prices be read, what is being
// watched, which strategy has earned trust, and which news has been weighed.
// Every value comes from saved records; nothing is estimated for display.
export function labDashboard(data: MarketWorkspace): DashboardTile[] {
  const latest = data.snapshots.map((s) => s.series.retrieved_at).filter((at) => Number.isFinite(Date.parse(at))).sort().at(-1);
  const market: DashboardTile = !data.config.credential_id
    ? { key: "market", label: "Market data", value: "Not connected", caption: "No prices can be observed yet", attention: true, action: { label: "Configure market data", href: "#connections" } }
    : latest
      ? { key: "market", label: "Market data", value: day(latest), caption: `Latest saved daily prices · ${data.snapshots.length} observation${data.snapshots.length === 1 ? "" : "s"}`, attention: false }
      : { key: "market", label: "Market data", value: "No prices saved", caption: "Key configured · refresh to verify access", attention: true };

  const us = data.config.watchlist.filter((i) => i.region === "US").length;
  const europe = data.config.watchlist.length - us;
  const watchlist: DashboardTile = { key: "watchlist", label: "Watchlist", value: String(data.config.watchlist.length), caption: `US ${us} · Europe ${europe}`, attention: data.config.watchlist.length === 0 };

  const ladders = data.strategies.map((s) => validationLadder(s, data.strategy_setups?.find((setup) => setup.strategy_id === s.id)));
  const backtested = ladders.filter((stages) => stages.some((stage) => stage.key === "backtest" && stage.state === "done")).length;
  const exactRules = ladders.filter((stages) => stages.some((stage) => stage.key === "rules" && stage.state === "done")).length;
  const strategies: DashboardTile = { key: "strategies", label: "Strategies backtested", value: `${backtested} of ${data.strategies.length}`, caption: `${exactRules} with exact rules · no backtest engine connected`, attention: false };

  const newsIDs = new Set((data.news?.items ?? []).map((item) => item.id));
  const reviewed = new Set(data.impacts.filter((run) => run.status === "completed" && run.reviewed).flatMap((run) => run.items.map((item) => item.news_id)).filter((id) => newsIDs.has(id)));
  const news: DashboardTile = { key: "news", label: "News impact reviewed", value: `${reviewed.size} of ${newsIDs.size}`, caption: newsIDs.size ? "Reviewed runs · materiality, not price forecasts" : "Check official sources to save news", attention: false };

  return [market, watchlist, strategies, news];
}
