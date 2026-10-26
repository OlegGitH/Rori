import type { Instrument, MarketConfig, MarketNews, MarketRun, MarketSnapshot, MarketWorkspace, NewsImpactRun, StrategySetup, StrategyAgentModel, StrategyRole } from "@lab/types/market";

export type ResearchDeliveryContext = { configID: string; snapshotID: string; strategySetupID: string };

export interface MarketService {
  load(): Promise<MarketWorkspace>;
  save(config: MarketConfig): Promise<MarketConfig>;
  refresh(instrument: Instrument): Promise<MarketSnapshot>;
  news(): Promise<MarketNews>;
  research(instrument: Instrument, context?: ResearchDeliveryContext): Promise<MarketRun>;
  run(id: string): Promise<MarketRun>;
  impacts(): Promise<NewsImpactRun[]>;
  analyzeNews(ids: string[], key?:string): Promise<{run:MarketRun;work_id:string}>;
  saveStrategy(setup:StrategySetup,key?:string):Promise<StrategySetup>;
}
async function request<T>(path: string, body?: unknown, key?:string): Promise<T> {
  const response = await fetch(path, { cache: "no-store", ...(body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": key??crypto.randomUUID() }, body: JSON.stringify(body) }) });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error ?? "Investment service is unavailable.");
  return data as T;
}
type DeliveryStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;
export class HTTPMarketService implements MarketService {
  private readonly researchKeys = new Map<string, string>();
  constructor(private readonly deliveryStorage?: DeliveryStorage) {}
  private storage() {
    try { return this.deliveryStorage ?? (typeof window === "undefined" ? null : window.sessionStorage); }
    catch { return null; }
  }
  saveStrategy(setup:StrategySetup,key?:string) {return request<StrategySetup>("/api/market/strategies",{strategy_id:setup.strategy_id,models:setup.models,rules:setup.rules},key);}
  load() { return request<MarketWorkspace>("/api/market"); }
  save(config: MarketConfig) { return request<MarketConfig>("/api/market/config", { provider: config.provider, credential_id: config.credential_id, strategy_id: config.strategy_id, model: config.model, watchlist: config.watchlist }); }
  async refresh(i: Instrument) { return (await request<{snapshot: MarketSnapshot}>("/api/market/market", {symbol:i.symbol,exchange:i.exchange})).snapshot; }
  async news() { return (await request<{news: MarketNews}>("/api/market/news", {})).news; }
  async research(i: Instrument, context?: ResearchDeliveryContext) {
    // A missing response can conceal accepted, billable work. Retain the key
    // until an actual run is acknowledged, independently for each saved scope.
    const scope = JSON.stringify([instrumentKey(i), context?.configID ?? "", context?.snapshotID ?? "", context?.strategySetupID ?? ""]);
    const storageKey = `investment-research-delivery:v1:${scope}`;
    let key = this.researchKeys.get(scope);
    // Persist only the opaque delivery key and record IDs, never credentials,
    // source text or financial observations. Storage may be unavailable.
    if (!key) { try { key = this.storage()?.getItem(storageKey) || undefined; } catch {} }
    key ??= crypto.randomUUID();
    this.researchKeys.set(scope, key);
    try { this.storage()?.setItem(storageKey, key); } catch {}
    const result = await request<{run: MarketRun}>("/api/market/research", {symbol:i.symbol,exchange:i.exchange}, key);
    if (!result?.run || typeof result.run.id !== "string" || !result.run.id || typeof result.run.status !== "string") {
      throw new Error("Research submission could not be confirmed. Retry to reconnect to the same request.");
    }
    this.researchKeys.delete(scope);
    try { this.storage()?.removeItem(storageKey); } catch {}
    return result.run;
  }
  run(id: string) { return request<MarketRun>(`/api/market/runs/${encodeURIComponent(id)}`); }
  impacts() { return request<NewsImpactRun[]>("/api/market/impacts"); }
  analyzeNews(news_ids: string[],key?:string) { return request<{run:MarketRun;work_id:string}>("/api/market/impact", {news_ids},key); }
}
export function instrumentKey(i: Instrument) { return `${i.symbol}:${i.exchange}`; }
export function executiveModels(models: MarketWorkspace["models"]) { return models.filter((m) => m.provider === "openai" && m.function_tools && m.mode !== "disabled"); }
export function strategyModels(models:StrategyAgentModel[],role:StrategyRole) {return models.filter((m)=>m.mode!=="disabled"&&(role!=="jarvis"||(m.provider==="openai"&&m.function_tools)));}
export function unavailableStrategyModel(m:StrategyAgentModel) {return !m.connected||m.status==="exhausted"||m.status==="unavailable";}
export function dateUTC(value?: string | null) { if (!value) return "Not recorded"; const d = new Date(value); return Number.isNaN(d.valueOf()) ? "Unknown date" : d.toISOString().replace("T", " ").slice(0, 16) + " UTC"; }
