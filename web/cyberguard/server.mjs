// CyberGuard website: a separate project site served under the Rori host.
// No dependencies. It keeps its own session cookie (a Rori personal token
// exchanged for a random session id), follows the project's public/private
// policy, and reaches the Rori API only through an allowlist of CyberGuard
// routes. It holds no data of its own.
import http from "node:http";
import { readFile } from "node:fs/promises";
import { randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";
import { dirname, resolve } from "node:path";

export const VERSION = "0.2.0";
const COOKIE = "rori_cyberguard_session", MAX_BODY = 64 * 1024, MAX_RESPONSE = 4 * 1024 * 1024, SESSION_MS = 12 * 3600 * 1000;
const directory = dirname(fileURLToPath(import.meta.url));
const files = new Map([["/", "index.html"], ["/index.html", "index.html"], ["/app.js", "app.js"], ["/operations.js", "operations.js"], ["/styles.css", "styles.css"]]);
const types = { html: "text/html; charset=utf-8", js: "application/javascript; charset=utf-8", css: "text/css; charset=utf-8", json: "application/json; charset=utf-8" };
const id = "[A-Za-z0-9_.:-]{1,128}";
const allowed = {
  GET: ["overview", "auth-failures", "assets", "honeytokens", "hypotheses", "investigations", "collectors", "observations", "cases", "patterns", "responses", "receipts", "signing-key", "integrations", "schedules", "peers", "packages", `evidence/${id}`, `hypotheses/${id}/versions`].map((p) => new RegExp(`^${p}$`)),
  POST: ["assets", "honeytokens", "hypotheses", "investigations", "collectors", "cases", "patterns", "responses", "integrations", "peers", "packages/export", "packages/import", `patterns/${id}/review`, `responses/${id}/decision`, `responses/${id}/rollback`, `integrations/${id}/test`, `packages/${id}/review`].map((p) => new RegExp(`^${p}$`)),
  PUT: [/^schedules$/],
  PATCH: [`assets/${id}`, `hypotheses/${id}`, `cases/${id}`].map((p) => new RegExp(`^${p}$`)),
  DELETE: [`assets/${id}`, `honeytokens/${id}`, `collectors/${id}`, `peers/${id}`].map((p) => new RegExp(`^${p}$`)),
};
const queryKeys = new Set(["hours", "limit", "project_id", "asset_id", "before", "proposal_id"]);

function origin(value) {
  const u = new URL(value);
  if (u.username || u.password || u.search || u.hash || !["", "/"].includes(u.pathname) || !["http:", "https:"].includes(u.protocol)) throw new Error("Use an origin URL");
  return u.origin;
}
function reply(res, status, body, type = types.json) {
  const headers = {
    "Content-Type": type, "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin", "X-Frame-Options": "DENY",
    "Permissions-Policy": "camera=(), microphone=(), geolocation=(), payment=()",
    "Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'",
  };
  if (body === null || body === undefined) { res.writeHead(status, headers); res.end(); return; }
  const payload = typeof body === "string" || Buffer.isBuffer(body) ? body : JSON.stringify(body);
  res.writeHead(status, { ...headers, "Content-Length": Buffer.byteLength(payload) });
  res.end(payload);
}
async function bounded(stream, max) {
  const chunks = []; let size = 0;
  for await (const chunk of stream) { size += chunk.length; if (size > max) { const e = new Error("too large"); e.status = 413; throw e; } chunks.push(chunk); }
  return Buffer.concat(chunks).toString("utf8");
}
const page = (title, body) => `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/styles.css"><title>${title}</title></head><body class="plain">${body}</body></html>`;

export function createServer({ projectID = process.env.CYBERGUARD_PROJECT_ID ?? "", apiOrigin = process.env.RORI_API_URL ?? "http://127.0.0.1:8080", publicURL = process.env.CYBERGUARD_PUBLIC_URL ?? "http://127.0.0.1:3900", fetcher = fetch, now = Date.now } = {}) {
  const base = origin(apiOrigin), site = origin(publicURL);
  const local = [base, site].every((v) => ["127.0.0.1", "localhost", "[::1]"].includes(new URL(v).hostname));
  if (fetcher===fetch && !local && (new URL(site).protocol!=="https:" && !["127.0.0.1","localhost","[::1]"].includes(new URL(site).hostname) || new URL(base).protocol!=="https:" && process.env.CYBERGUARD_ALLOW_INTERNAL_HTTP!=="true")) throw new Error("Remote CyberGuard and API origins require HTTPS");
  const secure = new URL(site).protocol === "https:" ? "; Secure" : "";
  const cookie = (value, age) => `${COOKIE}=${value}; Path=/; HttpOnly; SameSite=Strict; Max-Age=${age}${secure}`;
  const sessions = new Map(), attempts = new Map();
  const sameOrigin = (req) => req.headers.origin === site;

  async function backend(path, token, method = "GET", body, address) {
    const response = await fetcher(base + path, { method, body, redirect: "error", signal: AbortSignal.timeout(10000), cache: "no-store",
      headers: { Accept: "application/json", ...(address ? {"X-Forwarded-For":address}:{}), ...(token ? { Authorization: `Bearer ${token}` } : {}), ...(body ? { "Content-Type": "application/json" } : {}) } });
    if (response.status >= 300 && response.status < 400) throw new Error("backend redirect rejected");
    const raw = await bounded(response.body ?? [], MAX_RESPONSE);
    let data; try { data = raw ? JSON.parse(raw) : {}; } catch { throw new Error("invalid backend response"); }
    return { status: response.status, data };
  }
  async function identity(token,req) {
    const r = await backend("/v1/auth/me", token,"GET",undefined,req?.socket.remoteAddress?.replace(/^::ffff:/,""));
    if (r.status === 401 || r.status === 403) return null;
    if (r.status !== 200 || !r.data || typeof r.data !== "object") throw new Error("identity unavailable");
    if (["service_token","alien_token","collector_token"].includes(r.data.auth_method)) return null;
    return r.data;
  }
  async function policy() {
    const r = await backend(`/v1/project-sites/${encodeURIComponent(projectID)}/policy`);
    if (typeof r.data?.require_auth !== "boolean") throw new Error("policy unavailable");
    return r.data.require_auth;
  }
  function session(req) {
    const value = (req.headers.cookie ?? "").split(";").map((s) => s.trim()).find((s) => s.startsWith(COOKIE + "="))?.slice(COOKIE.length + 1);
    const saved = sessions.get(value);
    if (saved && saved.until > now()) return saved;
    if (saved) sessions.delete(value);
    return null;
  }

  return http.createServer(async (req, res) => {
    try {
      const rawPath = (req.url ?? "/").split("?")[0];
      if (/\\|%2e|%2f|%5c|\.\./i.test(rawPath)) return reply(res, 404, { error: "Not found" });
      const url = new URL(req.url ?? "/", "http://localhost"); const path = url.pathname;
      if (path === "/health" && req.method === "GET") return reply(res, 200, { app: "cyberguard", version: VERSION, status: "ok" });
      if (!/^[A-Za-z0-9_-]{1,128}$/.test(projectID)) return reply(res, 503, { error: "Configure CYBERGUARD_PROJECT_ID before opening CyberGuard." });
      if (!["GET", "HEAD"].includes(req.method) && !sameOrigin(req)) return reply(res, 403, { error: "Same-origin request required." });

      if (path === "/login" && req.method === "GET") return reply(res, 200, await readFile(resolve(directory, "login.html")), types.html);
      if (path === "/logout" && req.method === "POST") { const s = session(req); if (s) sessions.delete(s.id); res.setHeader("Set-Cookie", cookie("", 0)); res.setHeader("Location", "/login"); return reply(res, 303, ""); }
      if (path === "/login" && req.method === "POST") {
        if (!(req.headers["content-type"] ?? "").startsWith("application/x-www-form-urlencoded")) return reply(res, 415, { error: "Use the sign-in form." });
        const ip = req.socket.remoteAddress ?? "local", t = now();
        let a = attempts.get(ip); if (!a || a.until < t) { if (attempts.size >= 1000) attempts.delete(attempts.keys().next().value); a = { count: 0, until: t + 60000 }; attempts.set(ip, a); }
        if (++a.count > 10) return reply(res, 429, { error: "Too many sign-in attempts. Wait a minute." });
        const token = new URLSearchParams(await bounded(req, 4096)).get("token") ?? "";
        if (!/^[\x21-\x7e]{4,2048}$/.test(token) || (!local && token.length < 16) || !await identity(token,req)) return reply(res, 401, page("Sign-in failed", '<main class="narrow"><h1>Sign-in failed</h1><p>Check your Rori personal access token.</p><p><a href="/login">Try again</a></p></main>'), types.html);
        for (const [k, s] of sessions) if (s.until < t) sessions.delete(k);
        if (sessions.size >= 1000) sessions.delete(sessions.keys().next().value);
        const sid = randomBytes(32).toString("hex"); sessions.set(sid, { id: sid, token, until: t + SESSION_MS });
        res.setHeader("Set-Cookie", cookie(sid, SESSION_MS / 1000)); res.setHeader("Location", "/"); return reply(res, 303, "");
      }

      // The project's own public/private policy decides whether the landing page
      // and its public summary are visible without sign-in. Findings, failures,
      // honeytokens and hypotheses always need a signed-in member.
      if (path === "/api/public-summary" && req.method === "GET") {
        if (await policy()) return reply(res, 401, { error: "Sign in to continue." });
        // The API's public coverage route carries no organization data; a
        // member who is signed in gets the live page instead.
        const r = await backend(`/v1/project-sites/${encodeURIComponent(projectID)}/cyberguard-coverage`);
        if (r.status !== 200) return reply(res, 200, { public: true, techniques: [] });
        return reply(res, 200, { public: true, techniques: (r.data.techniques ?? []).map(({ id: tid, name, tactic, covered, note }) => ({ id: tid, name, tactic, covered, note })) });
      }
      if (["GET", "HEAD"].includes(req.method) && files.has(path)) {
        const file = files.get(path);
        if (file === "index.html" && await policy() && !session(req)) { res.setHeader("Location", "/login"); return reply(res, 303, ""); }
        return reply(res, 200, req.method === "HEAD" ? null : await readFile(resolve(directory, file)), types[file.split(".").at(-1)]);
      }

      const s = session(req);
      if (!s) { if (path.startsWith("/api/")) return reply(res, 401, { error: "Sign in to continue." }); res.setHeader("Location", "/login"); return reply(res, 303, ""); }
      const who = await identity(s.token,req);
      if (!who) { sessions.delete(s.id); res.setHeader("Set-Cookie", cookie("", 0)); return reply(res, 401, { error: "Your session has expired. Sign in again." }); }
      if (path === "/api/session" && req.method === "GET") return reply(res, 200, { id: who.id, name: who.name ?? "", role: who.role ?? "", project_id: projectID, version: VERSION, console: process.env.MISSION_CONTROL_PUBLIC_URL ?? "" });
      if (path.startsWith("/api/cyberguard/")) {
        const suffix = path.slice("/api/cyberguard/".length);
        if (!allowed[req.method]?.some((p) => p.test(suffix))) return reply(res, 404, { error: "Not found" });
        let body;
        if (["POST", "PATCH", "PUT"].includes(req.method)) {
          if (!(req.headers["content-type"] ?? "").startsWith("application/json")) return reply(res, 415, { error: "JSON body required." });
          body = await bounded(req, MAX_BODY);
        }
        const query = new URLSearchParams([...url.searchParams].filter(([k]) => queryKeys.has(k)));
        if (["investigations","collectors","observations","cases","patterns","responses","integrations","schedules"].includes(suffix) && req.method === "GET") query.set("project_id",projectID);
        if (["investigations","collectors","cases","patterns","responses","integrations","schedules"].includes(suffix) && ["POST","PUT"].includes(req.method) || /^packages\/[^/]+\/review$/.test(suffix) && req.method === "POST") { let input; try { input = JSON.parse(body); } catch { return reply(res, 400, { error: "Invalid JSON." }); } body = JSON.stringify({ ...input, project_id: projectID }); }
        const upstream = await backend(`/v1/cyberguard/${suffix}${query.size ? `?${query}` : ""}`, s.token, req.method, body,req.socket.remoteAddress?.replace(/^::ffff:/,""));
        return reply(res, upstream.status, upstream.data);
      }
      return reply(res, 404, { error: "Not found" });
    } catch (error) {
      reply(res, error.status === 413 ? 413 : 503, { error: error.status === 413 ? "Request exceeds the size limit." : "CyberGuard is unavailable. Retry shortly." });
    }
  });
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const host = process.env.HOST ?? "127.0.0.1", port = Number(process.env.PORT ?? 3900);
  const server = createServer();
  server.listen(port, host, () => console.log(`CyberGuard v${VERSION} listening on ${host}:${port}`));
  for (const signal of ["SIGTERM", "SIGINT"]) process.on(signal, () => { server.close(() => process.exit(0)); setTimeout(() => process.exit(1), 10000).unref(); });
}
