import {afterEach,describe,expect,it,vi} from "vitest";
import {readRecordHistory,historyRecordLink,historyRecordTitle,type HistoryFilter} from "@/services/record-history";
const filter:HistoryFilter={resource:"projects",query:"",project_id:"",status:"",limit:50};
const page={resource:"projects",items:[],has_more:false,start_cursor:"first-boundary",limit:50,as_of:"2026-10-26T12:00:00Z"};
afterEach(()=>vi.unstubAllGlobals());
describe("history transport and response contract",()=>{
 it("forwards cancellation and disables browser caching",async()=>{
  const fetcher=vi.fn().mockResolvedValue(Response.json(page));vi.stubGlobal("fetch",fetcher);const controller=new AbortController();
  expect(await readRecordHistory(filter,"",controller.signal)).toEqual(page);expect(fetcher).toHaveBeenCalledWith("/api/control-plane/record-history/projects?limit=50",{cache:"no-store",signal:controller.signal});
 });
 it.each([401,403,429,503])("does not call error %s an empty history",async status=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(Response.json({error:"Read refused"},{status})));await expect(readRecordHistory(filter,"")).rejects.toThrow("Read refused");});
 it.each([{resource:"runs"},{items:null},{has_more:"no"},{as_of:"invalid"},{has_more:true,next_cursor:""}])("rejects an invalid page instead of declaring complete history: %j",async change=>{
  vi.stubGlobal("fetch",vi.fn().mockResolvedValue(Response.json({...page,...change})));await expect(readRecordHistory(filter,"")).rejects.toThrow("invalid history page");
 });
 it("creates safe related links without inventing a deep-link contract",()=>{
  const row={id:"project/with spaces",created_at:"now",title:"Saved title",run_id:"run/a"};
  expect(historyRecordTitle(row)).toBe("Saved title");expect(historyRecordLink("projects",row)).toBe("/projects/project%2Fwith%20spaces");expect(historyRecordLink("runs",row)).toBe("/activity?run_id=project%2Fwith%20spaces");expect(historyRecordLink("work_items",row)).toBeNull();expect(historyRecordLink("alien_tasks",row)).toBe("/alien-agents#task=project%2Fwith%20spaces");
 });
});
