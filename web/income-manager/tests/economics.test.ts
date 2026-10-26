import {describe,it,expect} from "vitest";
import {scenarios,workLabel} from "../src/lib/economics";
import type {IncomeContent} from "../src/types";
const idea={units_low:0,units_high:4,price_pln:300,monthly_cost_pln:50,startup_cost_pln:100} as IncomeContent;
describe("Explicit income scenarios",()=>{
 it("keeps revenue separate from contribution and zero-sale losses",()=>{expect(scenarios(idea)).toEqual({revenueLow:0,revenueHigh:1200,contributionLow:-50,contributionHigh:1150,breakEvenUnits:1,noSaleLoss:-150});});
 it("does not invent break-even sales for an unpriced/free offer",()=>{expect(scenarios({...idea,price_pln:0}).breakEvenUnits).toBeNull();});
 it("does not call a completed model run a launched business",()=>{expect(workLabel("completed")).toBe("Draft ready");expect(workLabel("waiting_provider")).toBe("Waiting for provider");expect(workLabel("not_started")).toContain("not started");});
});
