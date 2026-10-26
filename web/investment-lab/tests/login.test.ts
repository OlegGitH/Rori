import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
const config = vi.hoisted(() => ({ project: "investment-project" }));
vi.mock("../src/lib/backend", async () => {
  const { sameOrigin } = await import("../src/lib/origin");
  return { apiOrigin: () => "http://127.0.0.1:8080", LAB_COOKIE: "investment_access", sameOrigin, projectID: () => { if (!config.project) throw Error("Missing configuration"); return config.project; } };
});
import { POST } from "../src/app/api/login/route";
const request = (body: string, origin = "http://127.0.0.1:3400") => new Request("http://127.0.0.1:3400/api/login", { method: "POST", headers: { Origin: origin, "Content-Type": "application/json" }, body });
beforeEach(() => { config.project = "investment-project"; vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 200 }))); });
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });
describe("project-scoped Investment sign-in", () => {
  it("checks project access with a trimmed token and stores only an HTTP-only cookie", async () => {
    const result = await POST(request(JSON.stringify({ token: "  local-test-token  " })));
    expect(result.status).toBe(200);
    expect(fetch).toHaveBeenCalledWith("http://127.0.0.1:8080/v1/projects/investment-project/site-access", expect.objectContaining({ headers: { Authorization: "Bearer local-test-token" }, cache: "no-store", redirect: "error" }));
    const cookie = result.headers.get("set-cookie");
    expect(cookie).toContain("HttpOnly"); expect(cookie).toMatch(/SameSite=strict/i);
    expect(await result.json()).toEqual({ ok: true });
  });
  it("rejects unconfigured projects before sending credentials", async () => {
    config.project = "";
    const result = await POST(request('{"token":"local-test-token"}'));
    expect(result.status).toBe(503); expect(fetch).not.toHaveBeenCalled();
    expect(result.headers.get("set-cookie")).toBeNull();
  });
  it.each([401, 403, 404, 429, 503])("does not create a session after upstream status %s", async status => {
    vi.mocked(fetch).mockResolvedValueOnce(new Response(null, { status }));
    const result = await POST(request('{"token":"local-test-token"}'));
    expect(result.status).toBe(status === 401 ? 401 : [403, 404].includes(status) ? 403 : 503);
    expect(result.headers.get("set-cookie")).toBeNull();
  });
  it("rejects cross-origin requests before reading credentials", async () => {
    expect((await POST(request('{"token":"private"}', "https://other.example"))).status).toBe(403);
    expect(fetch).not.toHaveBeenCalled();
  });
  it.each(["{invalid", "null", "{}", '{"token":12}', '{"token":""}', '{"token":"line\\nbreak"}'])("rejects malformed or invalid login data %s", async body => {
    const result = await POST(request(body));
    expect(result.status).toBe(400); expect(fetch).not.toHaveBeenCalled();
  });
  it("bounds streamed UTF-8 bytes before JSON parsing", async () => {
    expect((await POST(request(JSON.stringify({ token: "界".repeat(2000) })))).status).toBe(413);
    expect(fetch).not.toHaveBeenCalled();
  });
  it("does not expose provider responses or credentials on network errors", async () => {
    vi.mocked(fetch).mockRejectedValueOnce(Error("private-response-do-not-echo"));
    const result = await POST(request('{"token":"private-token"}'));
    expect(result.status).toBe(503); expect(await result.text()).not.toMatch(/private/);
  });
  it("uses secure cookies in production", async () => {
    vi.stubEnv("JARVIS_ENV", "production");
    expect((await POST(request('{"token":"local-test-token"}'))).headers.get("set-cookie")).toContain("Secure");
  });
});
