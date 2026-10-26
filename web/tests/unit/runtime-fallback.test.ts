import {describe,expect,it} from "vitest";
import {compatibleStandby} from "@/features/alien-agents/runtime-fallback-panel";
import type {SessionWorker} from "@/types/session-workers";
describe("standby eligibility",()=>{
 const source={id:"one",agent_id:"a",runtime:"codex",project_id:"p",host_ref:"host",workspace_ref:"workspace",requested_mode:"read-only",allowed_mode:"read-only"} as SessionWorker;
 const target={...source,id:"two",agent_id:"b",runtime:"claude",model:"claude-opus-5-5"} as SessionWorker;
 it("offers another signed-in runtime on the same workspace",()=>expect(compatibleStandby(source,target)).toBe(true));
 it.each([{host_ref:"other"},{host_ref:""},{workspace_ref:"other"},{project_id:"other"},{model:""},{runtime:"codex"},{requested_mode:"workspace-write",allowed_mode:"workspace-write"}])("excludes incompatible or more privileged targets %j",patch=>expect(compatibleStandby(source,{...target,...patch} as SessionWorker)).toBe(false));
});
