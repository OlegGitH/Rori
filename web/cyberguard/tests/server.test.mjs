import test from "node:test";
import assert from "node:assert/strict";
import { createServer } from "../server.mjs";

// A fake Rori API: records what the site asks for and answers like the real
// one. Nothing here touches the network.
function fakeAPI({ requireAuth = true, tokens = { "good-token-0123456789": { id: "u1", name: "Ann", role: "admin" } } } = {}) {
  const calls = [];
  const fetcher = async (url, init = {}) => {
    const u = new URL(url); const auth = init.headers?.Authorization ?? ""; const token = auth.replace("Bearer ", "");
    calls.push({ path: u.pathname + u.search, method: init.method ?? "GET", token, body: init.body });
    const json = (status, body) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
    if (u.pathname.endsWith("/cyberguard-coverage")) return requireAuth ? json(404, { error: "record not found" }) : json(200, { public: true, techniques: [{ id: "T1110", name: "Brute force", tactic: "CA", covered: true, rules: ["auth-failure-burst"] }, { id: "T1190", name: "Exploit", tactic: "IA", covered: false, note: "Needs WAF telemetry" }] });
    if (u.pathname.startsWith("/v1/project-sites/")) return json(200, { require_auth: requireAuth });
    if (u.pathname === "/v1/auth/me") return tokens[token] ? json(200, tokens[token]) : json(401, { error: "unauthorized" });
    if (!tokens[token]) return json(401, { error: "unauthorized" });
    if (u.pathname === "/v1/cyberguard/overview") return json(200, { techniques: [{ id: "T1110", name: "Brute force", tactic: "CA", covered: true, rules: ["auth-failure-burst"] }], assets: [{ id: "a" }], last_scan: null, findings: {}, honeytokens: [], hypotheses: [], auth_failures_24h: 0 });
    if (u.pathname === "/v1/cyberguard/investigations" && init.method === "POST") return json(201, { id: "t1", ref: "ALT-000099", body: JSON.parse(init.body) });
    if (u.pathname === "/v1/cyberguard/honeytokens" && init.method === "POST") return json(201, { id: "h1", token: "jv_pat_secret" });
    return json(200, { ok: true, path: u.pathname + u.search, method: init.method ?? "GET" });
  };
  return { fetcher, calls };
}

async function start(options) {
  const server = createServer({ projectID: "proj1", apiOrigin: "http://api.test", publicURL: "http://site.test", ...options });
  await new Promise((ok) => server.listen(0, "127.0.0.1", ok));
  const base = `http://127.0.0.1:${server.address().port}`;
  return { base, close: () => new Promise((ok) => server.close(ok)) };
}
const noRedirect = { redirect: "manual" };

async function signIn(base, token = "good-token-0123456789") {
  const response = await fetch(`${base}/login`, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded", Origin: "http://site.test" }, body: `token=${token}`, ...noRedirect });
  return { status: response.status, cookie: (response.headers.get("set-cookie") ?? "").split(";")[0] };
}

test("health answers without configuration and private sites redirect anonymous visitors to sign in", async () => {
  const api = fakeAPI(); const { base, close } = await start({ fetcher: api.fetcher });
  try {
    const health = await fetch(`${base}/health`); assert.equal(health.status, 200); assert.equal((await health.json()).app, "cyberguard");
    const home = await fetch(base, noRedirect); assert.equal(home.status, 303); assert.equal(home.headers.get("location"), "/login");
    const data = await fetch(`${base}/api/cyberguard/overview`); assert.equal(data.status, 401);
    const summary = await fetch(`${base}/api/public-summary`); assert.equal(summary.status, 401);
    assert.ok(!api.calls.some((c) => c.path.startsWith("/v1/cyberguard")), "no data left the API for an anonymous visitor");
  } finally { await close(); }
});

test("sign-in exchanges a Rori token for a session cookie; the token never returns to the browser and a bad token is refused", async () => {
  const api = fakeAPI(); const { base, close } = await start({ fetcher: api.fetcher });
  try {
    const bad = await signIn(base, "wrong"); assert.equal(bad.status, 401);
    const { status, cookie } = await signIn(base); assert.equal(status, 303); assert.match(cookie, /^rori_cyberguard_session=[0-9a-f]{64}$/);
    const session = await fetch(`${base}/api/session`, { headers: { cookie } }); const who = await session.json();
    assert.equal(who.role, "admin"); assert.equal(who.project_id, "proj1"); assert.ok(!JSON.stringify(who).includes("good-token"));
    const overview = await fetch(`${base}/api/cyberguard/overview`, { headers: { cookie } }); assert.equal(overview.status, 200);
    assert.equal(api.calls.at(-1).token, "good-token-0123456789", "the site presents the member's own token upstream");
    const headers = overview.headers; assert.equal(headers.get("x-frame-options"), "DENY"); assert.match(headers.get("content-security-policy"), /frame-ancestors 'none'/); assert.equal(headers.get("cache-control"), "private, no-store");
  } finally { await close(); }
});

test("only allowlisted CyberGuard routes are forwarded, with bounded query keys and the site's project id", async () => {
  const api = fakeAPI(); const { base, close } = await start({ fetcher: api.fetcher });
  try {
    const { cookie } = await signIn(base);
    const h = { cookie, Origin: "http://site.test", "Content-Type": "application/json" };
    assert.equal((await fetch(`${base}/api/cyberguard/auth-failures?hours=48&evil=1`, { headers: h })).status, 200);
    assert.equal(api.calls.at(-1).path, "/v1/cyberguard/auth-failures?hours=48");
    assert.equal((await fetch(`${base}/api/cyberguard/investigations`, { headers: h })).status, 200);
    assert.equal(api.calls.at(-1).path, "/v1/cyberguard/investigations?project_id=proj1");
    const assign = await fetch(`${base}/api/cyberguard/investigations`, { method: "POST", headers: h, body: JSON.stringify({ agent_id: "ag1", note: "x", project_id: "other" }) });
    assert.equal(assign.status, 201); assert.equal(JSON.parse(api.calls.at(-1).body).project_id, "proj1", "the site pins its own project");
    for (const path of ["users", "settings", "cyberguard/overview/../../users", "cyberguard/platform/organizations"]) {
      assert.equal((await fetch(`${base}/api/${path}`, { headers: h })).status, 404, path);
    }
    assert.equal((await fetch(`${base}/api/cyberguard/honeytokens/h1`, { method: "PATCH", headers: h, body: "{}" })).status, 404);
    assert.equal((await fetch(`${base}/api/cyberguard/assets`, { method: "POST", headers: { cookie, Origin: "http://evil.test", "Content-Type": "application/json" }, body: "{}" })).status, 403);
    assert.equal((await fetch(`${base}/api/cyberguard/assets`, { method: "POST", headers: { cookie, Origin: "http://site.test" }, body: "{}" })).status, 415);
    const planted = await fetch(`${base}/api/cyberguard/honeytokens`, { method: "POST", headers: h, body: JSON.stringify({ label: "x" }) });
    assert.equal(planted.headers.get("cache-control"), "private, no-store"); assert.equal((await planted.json()).token, "jv_pat_secret");
  } finally { await close(); }
});

test("a public project shows only the coverage summary to anonymous visitors", async () => {
  const api = fakeAPI({ requireAuth: false }); const { base, close } = await start({ fetcher: api.fetcher });
  try {
    const home = await fetch(base); assert.equal(home.status, 200); assert.match(await home.text(), /CyberGuard/);
    const summary = await fetch(`${base}/api/public-summary`); assert.equal(summary.status, 200);
    const body = await summary.json(); assert.equal(body.public, true); assert.equal(body.techniques.length, 2); assert.ok(!("rules" in body.techniques[0]));
    assert.ok(api.calls.filter((c) => c.path.includes("cyberguard-coverage")).every((c) => c.token === ""), "the anonymous summary presents no credential");
    assert.equal((await fetch(`${base}/api/cyberguard/auth-failures`)).status, 401, "data still needs a member");
  } finally { await close(); }
});

test("sign-in attempts are rate limited per address", async () => {
  const api = fakeAPI(); const { base, close } = await start({ fetcher: api.fetcher });
  try {
    let last = 0;
    for (let i = 0; i < 12; i++) last = (await signIn(base, "wrong")).status;
    assert.equal(last, 429);
  } finally { await close(); }
});

test('operational lists and mutations remain pinned to this project and never forward collector protocol',async()=>{const api=fakeAPI();const {base,close}=await start({fetcher:api.fetcher});try{const {cookie}=await signIn(base);const headers={cookie,Origin:'http://site.test','Content-Type':'application/json','X-Forwarded-For':'203.0.113.99'};const listed=await fetch(base+'/api/cyberguard/observations?project_id=other&asset_id=a&before=cursor&sql=bad',{headers});assert.equal(listed.status,200);assert.equal(api.calls.at(-1).path,'/v1/cyberguard/observations?project_id=proj1&asset_id=a&before=cursor');const saved=await fetch(base+'/api/cyberguard/cases',{method:'POST',headers,body:JSON.stringify({project_id:'other',title:'fixture'})});assert.equal(saved.status,200);assert.equal(JSON.parse(api.calls.at(-1).body).project_id,'proj1');const denied=await fetch(base+'/api/cyberguard/collector/enforcement',{headers});assert.equal(denied.status,404);const noOrigin=await fetch(base+'/api/cyberguard/responses/x/decision',{method:'POST',headers:{cookie,'Content-Type':'application/json'},body:'{}'});assert.equal(noOrigin.status,403)}finally{await close()}});

test('automation service tokens cannot create interactive browser sessions',async()=>{const api=fakeAPI({tokens:{'service-token-0123456789':{id:'automation',role:'admin',auth_method:'service_token'}}});const {base,close}=await start({fetcher:api.fetcher});try{const result=await signIn(base,'service-token-0123456789');assert.equal(result.status,401);assert.equal(result.cookie,'')}finally{await close()}});
