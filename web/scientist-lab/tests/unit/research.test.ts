import {describe,it,expect,vi,afterEach} from "vitest";
import {researchLevel,maturity,href,routes} from "../../src/lib/views";
import {researchService} from "../../src/lib/service";
import {sameOrigin} from "../../src/lib/origin";
import {boundedText} from "../../src/lib/body";
import type {ResearchRecord} from "../../src/types";
const record=(kind:string,data:Record<string,unknown>={},status="draft",origin:ResearchRecord["origin"]="user"):ResearchRecord=>({id:"12345678-1234-1234-1234-123456789abc",project_id:"project",ref:"SCI-001",kind,title:"Test",status,origin,data,version:1,method_locked_at:null,method_hash:null,actor:"owner",created_at:"2026-10-18T00:00:00Z",updated_at:"2026-10-18T00:00:00Z",archived_at:null});
afterEach(()=>vi.unstubAllGlobals());
describe("scientific truth",()=>{
 it("never grants progress for seed publications",()=>expect(researchLevel([record("publication",{url:"https://example.org",peer_reviewed:"accepted",review_evidence:"https://example.org/review"},"published","seed")]).level).toBe(0));
 it("does not certify synthetic fixtures as experiments",()=>expect(researchLevel([record("experiment_run",{artifact_hash:"abc",artifact_url:"https://example.org"},"completed","fixture")]).level).toBe(0));
 it("bases apprenticeship on critical reading and questions",()=>expect(researchLevel([record("paper",{},"read"),record("question")]).level).toBe(1));
 it("requires an artifact for imported experiments",()=>{expect(researchLevel([record("experiment_run",{artifact_hash:"abc"},"imported","import")]).level).toBe(0);expect(researchLevel([record("experiment_run",{artifact_hash:"abc",artifact_url:"https://example.org"},"imported","import")]).level).toBe(2)});
 it("does not use unread papers as literature coverage",()=>expect(maturity([record("paper",{},"to_read","seed")]).find(d=>d.axis==="Literature records")?.score).toBe(0));
 it("keeps unknown fields out of maturity credit",()=>expect(maturity([record("study",{unsupported_score:100})]).filter(d=>d.score>0)).toEqual([]));
 it("has permanent routes for every main workspace",()=>{expect(href(record("notebook"))).toContain("/notebook/");expect(Object.keys(routes).length).toBeGreaterThan(20)});
});
describe("request boundaries",()=>{
 it("rejects missing and cross origins",()=>{expect(sameOrigin(new Request("http://localhost:3600/api"))).toBe(false);expect(sameOrigin(new Request("http://localhost:3600/api",{headers:{origin:"https://evil.example"}}))).toBe(false);expect(sameOrigin(new Request("http://localhost:3600/api",{headers:{origin:"http://localhost:3600"}}))).toBe(true)});
 it("bounds streamed bytes",async()=>{await expect(boundedText(new Request("http://localhost",{method:"POST",body:"abc"}),2)).rejects.toThrow(RangeError)});
 it("preserves stable keys and versions",async()=>{const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify(record("question"))));vi.stubGlobal("fetch",fetcher);await researchService.save({kind:"question",title:"Test",status:"question",data:{question:"Why?"},origin:"user",base_version:2},"stable-key","record-id");const [url,init]=fetcher.mock.calls[0];expect(url).toBe("/api/science/records/record-id");expect(init.method).toBe("PUT");expect(init.headers["Idempotency-Key"]).toBe("stable-key");expect(JSON.parse(init.body).base_version).toBe(2)});
 it("surfaces durable conflicts",async()=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(JSON.stringify({error:"record changed"}),{status:409})));await expect(researchService.board()).rejects.toThrow("record changed")});
});

import {maturityState,maturitySummary} from "../../src/lib/views";
describe("maturity checklist",()=>{
 it("counts only fully documented items as done",()=>{expect(maturitySummary([{axis:"a",score:100},{axis:"b",score:60},{axis:"c",score:0}])).toEqual({done:1,total:3});});
 it("labels each item done, partial or missing",()=>{expect([100,40,0].map(maturityState)).toEqual(["done","partial","missing"]);});
});
