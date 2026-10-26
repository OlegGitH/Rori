import { describe,it,expect,vi,afterEach } from "vitest";
import { connectionStatus,isStale,brokerRetrySeconds,brokerMoney,HTTPBrokerService,needsBrokerVerification } from "../src/services/brokers";
import type { BrokerConnection } from "../src/types/brokers";
const checked="2026-10-09T10:00:00Z";
const connection:BrokerConnection={id:"id",ref:"TEST",provider:"alpaca",environment:"paper",label:"Test",credential_id:"key",created_at:checked,disconnected:false,latest:null,last_good:null};
const good={id:"snap",ref:"TEST-SNAPSHOT",connection_id:"id",checked_at:checked,status:"connected",retry_after:0,portfolio:{account:"••••1234",currency:"USD",total_value:"100",available_cash:"0",positions:[],total_positions:0,truncated:false}};
afterEach(()=>vi.unstubAllGlobals());
describe("broker snapshot truth",()=>{
 it("saved credentials do not imply connection",()=>{expect(connectionStatus(connection)).toBe("Not verified yet");expect(brokerMoney(undefined,"USD")).toBe("Not supplied");expect(brokerMoney("0","USD")).toBe("0 USD")});
 it("failed latest sync leaves old observations visibly stale",()=>{const c={...connection,latest:{...good,status:"authentication_failed",portfolio:null},last_good:good};expect(connectionStatus(c)).toBe("Key rejected");expect(isStale(c,Date.parse(checked))).toBe(true)});
 it("old successful snapshots become stale and disconnect takes precedence",()=>{const c={...connection,latest:good,last_good:good};expect(isStale(c,Date.parse(checked)+900001)).toBe(true);expect(connectionStatus({...c,disconnected:true})).toBe("Disconnected")});
 it("revoked keys override historical success without inventing a new check",()=>{const c={...connection,credential_status:"revoked" as const,latest:good,last_good:good};expect(connectionStatus(c)).toBe("Stored key revoked");expect(isStale(c,Date.parse(checked))).toBe(true)});
 it("key rotation requires fresh verification and bypasses the old cache timer",()=>{const c={...connection,latest:good,last_good:good,credential_updated_at:"2026-10-09T10:00:01Z"};expect(needsBrokerVerification(c)).toBe(true);expect(connectionStatus(c)).toBe("Keys changed · verify again");expect(isStale(c,Date.parse(checked))).toBe(true);expect(brokerRetrySeconds(c,Date.parse(checked))).toBe(0)});
 it("rate-limit retry countdown uses the longer broker wait",()=>{const c={...connection,latest:{...good,status:"rate_limited",retry_after:120}};expect(brokerRetrySeconds(c,Date.parse(checked)+30000)).toBe(90);expect(brokerRetrySeconds(c,Date.parse(checked)+180000)).toBe(0)});
 it("service sends keys only in credential POST bodies",async()=>{const fetch=vi.fn().mockResolvedValue(new Response(JSON.stringify({id:"credential"})));vi.stubGlobal("fetch",fetch);await new HTTPBrokerService().saveKeys({provider:"alpaca",environment:"paper",label:"Mine",api_key:"private-key",api_secret:"private-secret"});expect(fetch.mock.calls[0][0]).toBe("/api/brokers/credentials");expect(fetch.mock.calls[0][1].body).toContain("private-secret");expect(fetch.mock.calls[0][1].headers).not.toHaveProperty("Authorization")});
 it("API errors do not replace records with fake data",async()=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(JSON.stringify({error:"Administrator required"}),{status:403})));await expect(new HTTPBrokerService().load()).rejects.toThrow("Administrator required")});
});
