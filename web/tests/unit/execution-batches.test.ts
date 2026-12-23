import { describe, expect, it } from "vitest";
import { batchProgress, terminalRun, windowRemaining } from "@/features/work/execution-batch-model";
import type { ExecutionBatch } from "@/types/execution-batches";
describe("durable execution queue view model",()=>{
 it("keeps provider waiting and cancellation in active counts",()=>{
  const batch={items:[{status:"completed",run_id:"1"},{status:"waiting_provider",run_id:"2"},{status:"cancel_requested",run_id:"3"},{status:"pending",run_id:null},{status:"failed",run_id:"4"}]} as ExecutionBatch;
  expect(batchProgress(batch)).toEqual({finished:2,active:2,pending:1,percent:40});
  expect(terminalRun("waiting_provider")).toBe(false);
 });
 it("handles empty queues and fixed windows without extending time",()=>{
  expect(batchProgress({items:[]} as unknown as ExecutionBatch).percent).toBe(0);
  const now=Date.parse("2026-10-19T00:00:00Z");
  expect(windowRemaining("2026-10-19T07:00:00Z",now)).toBe("7h 0m remaining");
  expect(windowRemaining("2026-10-18T23:59:00Z",now)).toBe("Admission window ended");
  expect(windowRemaining(null,now)).toBe("No admission deadline");
 });
});

import { executionBatchService } from "@/services/execution-batches";
import { afterEach, vi } from "vitest";
afterEach(()=>vi.unstubAllGlobals());
describe("execution queue service contract",()=>{
 it("sends stable creation keys and explicit selections, never a caller organization",async()=>{
  const fetch=vi.fn().mockResolvedValue(new Response(JSON.stringify({id:"batch",status:"paused"}),{status:201}));vi.stubGlobal("fetch",fetch);
  const input={title:"Work",mode:"window" as const,hours:3,concurrency:1,pause_on_failure:true,work_ids:["task"]};
  await executionBatchService.create(input,"stable-key");
  const [path,init]=fetch.mock.calls[0];expect(path).toBe("/api/control-plane/execution-batches");expect(init.headers["Idempotency-Key"]).toBe("stable-key");expect(JSON.parse(init.body)).toEqual(input);
 });
 it("separates stopping admissions from active-run cancellation and preserves API errors",async()=>{
  const fetch=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({status:"stopped"}))).mockResolvedValueOnce(new Response(JSON.stringify({error:"Creator inactive"}),{status:409}));vi.stubGlobal("fetch",fetch);
  await executionBatchService.control("batch","stop");expect(fetch.mock.calls[0][0]).toBe("/api/control-plane/execution-batches/batch/stop");
  await expect(executionBatchService.control("batch","cancel-active")).rejects.toThrow("Creator inactive");expect(fetch.mock.calls[1][0]).toBe("/api/control-plane/execution-batches/batch/cancel-active");
 });
});
