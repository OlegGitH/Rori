// @vitest-environment jsdom
import {afterEach,beforeEach,describe,expect,it,vi} from "vitest";
import {cleanup,fireEvent,render,screen,waitFor} from "@testing-library/react";
import {RecordHistoryPage} from "@/features/records/record-history-page";
import {readRecordHistory,recordHistoryURL,type RecordPage} from "@/services/record-history";
vi.mock("@/services/record-history",async original=>({...await original<typeof import("@/services/record-history")>(),readRecordHistory:vi.fn()}));
const at="2026-10-26T12:00:00Z";
const page=(title:string,more=false):RecordPage=>({resource:"projects",items:[{id:title,ref:title,title,created_at:at}],has_more:more,start_cursor:"first-boundary",next_cursor:more?"opaque-next":undefined,as_of:at,limit:50});
beforeEach(()=>vi.resetAllMocks());afterEach(cleanup);
describe("complete record history",()=>{
 it("can reach older records and return without a100-record cutoff",async()=>{
  vi.mocked(readRecordHistory).mockResolvedValueOnce(page("Newest",true)).mockResolvedValueOnce(page("Record151")).mockResolvedValueOnce(page("Newest",true));
  render(<RecordHistoryPage/>);await screen.findByRole("heading",{name:"Newest"});
  fireEvent.click(screen.getByRole("button",{name:"Older records"}));await screen.findByRole("heading",{name:"Record151"});
  expect(screen.getByText("Page 2 · End of matching history")).toBeTruthy();
  expect((screen.getByRole("button",{name:"Older records"}) as HTMLButtonElement).disabled).toBe(true);
  expect(vi.mocked(readRecordHistory).mock.calls[1][1]).toBe("opaque-next");
  fireEvent.click(screen.getByRole("button",{name:"Previous"}));await screen.findByRole("heading",{name:"Newest"});
  expect(vi.mocked(readRecordHistory).mock.calls[2][1]).toBe("first-boundary");
 });
 it("resets cursor traversal when applying filters or starting fresh",async()=>{
  vi.mocked(readRecordHistory).mockResolvedValue(page("Saved",true));render(<RecordHistoryPage/>);await screen.findByRole("heading",{name:"Saved"});
  fireEvent.click(screen.getByRole("button",{name:"Older records"}));await waitFor(()=>expect(screen.getByRole("navigation",{name:"History pages"}).textContent).toContain("Page 2"));
  fireEvent.change(screen.getByLabelText("Search saved records"),{target:{value:"  target  "}});fireEvent.click(screen.getByRole("button",{name:"Apply filters"}));
  await waitFor(()=>expect(vi.mocked(readRecordHistory).mock.lastCall?.slice(0,2)).toEqual([expect.objectContaining({query:"target"}),""]));
  fireEvent.click(screen.getByRole("button",{name:"Start fresh"}));await waitFor(()=>expect(vi.mocked(readRecordHistory).mock.lastCall?.[1]).toBe(""));
 });
 it("ignores a late response after a different filter was selected",async()=>{
  let finish!:(value:RecordPage)=>void;
  vi.mocked(readRecordHistory).mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve})).mockResolvedValue(page("Current"));
  render(<RecordHistoryPage/>);fireEvent.change(screen.getByLabelText("Search saved records"),{target:{value:"new"}});fireEvent.click(screen.getByRole("button",{name:"Apply filters"}));
  await screen.findByRole("heading",{name:"Current"});finish(page("Obsolete"));await waitFor(()=>expect(screen.queryByRole("heading",{name:"Obsolete"})).toBeNull());
 });
 it("reports failed reads and offers an explicit fresh retry",async()=>{
  vi.mocked(readRecordHistory).mockRejectedValueOnce(Error("Access check throttled")).mockResolvedValueOnce(page("Recovered"));
  render(<RecordHistoryPage/>);expect((await screen.findByRole("alert")).textContent).toContain("throttled");
  fireEvent.click(screen.getByRole("button",{name:"Retry from first page"}));await screen.findByRole("heading",{name:"Recovered"});
 });
 it("keeps search literal and does not accept an organization override",()=>{
  const url=recordHistoryURL({resource:"events",query:"%' OR true --",project_id:"PRJ-1",status:"",limit:100},"cursor+/=");
  const params=new URL("http://local"+url).searchParams;expect(params.get("query")).toBe("%' OR true --");expect(params.get("cursor")).toBe("cursor+/=");expect(params.has("organization_id")).toBe(false);
 });
});
