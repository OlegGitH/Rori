import {afterEach,describe,expect,it,vi} from "vitest";
import {HTTPMarketService,strategyModels,unavailableStrategyModel} from "../src/services/market";
import type {StrategyAgentModel} from "../src/types/market";
const profile=(reference:string,provider:string,changes:Partial<StrategyAgentModel>={}):StrategyAgentModel=>({reference,provider,model:reference,function_tools:true,mode:"auto",status:"available",status_reason:"",connected:true,...changes});
describe("per-strategy team contract",()=>{
 afterEach(()=>vi.unstubAllGlobals());
 it("allows different specialist providers while keeping a tool-capable OpenAI coordinator",()=>{
  const models=[profile("openai::a","openai"),profile("anthropic::b","anthropic"),profile("google-gemini::c","google-gemini"),profile("openai::off","openai",{mode:"disabled"}),profile("openai::text","openai",{function_tools:false})];
  expect(strategyModels(models,"jarvis").map(m=>m.reference)).toEqual(["openai::a"]);
  expect(strategyModels(models,"research").map(m=>m.reference)).toContain("anthropic::b");
  expect(strategyModels(models,"critic").map(m=>m.reference)).toContain("google-gemini::c");
  expect(strategyModels(models,"research").map(m=>m.reference)).not.toContain("openai::off");
 });
 it.each([{connected:false},{status:"exhausted"},{status:"unavailable"}])("marks unready choices unavailable: %s",change=>{expect(unavailableStrategyModel(profile("openai::a","openai",change))).toBe(true)});
 it("allows connected profiles without claiming a measured success",()=>{expect(unavailableStrategyModel(profile("anthropic::test","anthropic",{status:"unknown"}))).toBe(false)});
 it("persists only the typed strategy selection and preserves a retry key",async()=>{
  const fetcher=vi.fn().mockResolvedValue(Response.json({id:"new",strategy_id:"macd"}));vi.stubGlobal("fetch",fetcher);
  const setup={id:"old",ref:"WRK-old",strategy_id:"macd",models:{research:"anthropic::test",critic:"google-gemini::test"},rules:null,created_at:"2026-10-10"};
  await new HTTPMarketService().saveStrategy(setup,"repeat-key");
  const [url,init]=fetcher.mock.calls[0];expect(url).toBe("/api/market/strategies");expect(init.headers["Idempotency-Key"]).toBe("repeat-key");expect(JSON.parse(init.body)).toEqual({strategy_id:"macd",models:setup.models,rules:null});
 });
});
