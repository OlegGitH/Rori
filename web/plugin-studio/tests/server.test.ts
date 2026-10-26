import { afterEach, describe, it, expect } from 'vitest';
import type { AddressInfo } from 'node:net';
import { createApp } from '../src/server';
import packageMetadata from '../package.json';
import { IDEA_SOURCE, type WorkRecord } from '../src/domain';
import { starterIdeas } from '../src/starters';
const closers: Array<() => Promise<void>> = [];
afterEach(async () => { for (const close of closers.splice(0)) await close() });
async function fixture(options: { down?: boolean; redirect?: boolean } = {}) {
  let down = options.down ?? false; const calls: Array<{ url: string; options: RequestInit }> = []; const records: WorkRecord[] = [{ id: 'idea', ref: 'WRK-1', kind: 'input', title: starterIdeas[0].title, project_id: 'project', run_id: null, status: 'saved', created_at: 'now', brief: { source: IDEA_SOURCE, content: JSON.stringify(starterIdeas[0].spec), context: '' } }];
  const fetcher: typeof fetch = async (input, init = {}) => {    
const url = String(input); calls.push({ url, options: init }); const header = init.headers as Record<string, string>;
    if (options.redirect) return new Response(null, { status: 302, headers: { Location: 'https://other.invalid' } });
    if (down) return Response.json({ error: 'private-response-not-exposed' }, { status: 503 });
    if (url.endsWith('/v1/auth/me')) return Response.json({ id: 'owner', name: 'Owner', role: header.Authorization?.includes('viewer') ? 'viewer' : 'admin', organization_id: 'org' });
    if (url.endsWith('/site-access')) return Response.json({ allowed: true });
    if (url.endsWith('/v1/alien-agents') || url.endsWith('/v1/alien-tasks') || url.includes('/v1/runs?')) return Response.json([]);
    if (url.endsWith('/usage')) return Response.json({ totals: { total_tokens: 0 } });
    if (url.endsWith('/v1/projects/project')) return Response.json({ id: 'project', ref: 'PRJ-1', title: 'Plugin Studio', version: '0.1.0' });
    if (url.includes('/v1/work-items?')) return Response.json(records);
    if (url.includes('/v1/work-items/')) return Response.json(records[0]);
    if (url.endsWith('/v1/work-items') && init.method === 'POST') { const record = { ...JSON.parse(String(init.body)), id: 'new-idea', ref: 'WRK-2' }; records.push(record); return Response.json(record, { status: 201 }); }
    return Response.json({ error: 'Not found' }, { status: 404 });
  };
  const server = createApp({ projectID: 'project', fetcher, publicURL: 'http://127.0.0.1:3800' }); await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve)); closers.push(() => new Promise(resolve => { server.closeAllConnections(); server.close(() => resolve()) })); const base = 'http://127.0.0.1:' + (server.address() as AddressInfo).port;
  async function login(token = 'owner-fixture-token') { const response = await fetch(base + '/api/login', { method: 'POST', headers: { Origin: 'http://127.0.0.1:3800', 'Content-Type': 'application/json' }, body: JSON.stringify({ token }) }); return { response, cookie: response.headers.get('set-cookie')?.split(';')[0] ?? '' }; }
  return { base, calls, records, login, offline: () => { down = true } };
}
describe('private Plugin Studio server', () => {
  it('health is web-serving only, private data is not available anonymously', async () => { const f = await fixture(); expect(await (await fetch(f.base + '/health')).json()).toMatchObject({ status: 'serving', version: packageMetadata.version }); expect((await fetch(f.base + '/api/board')).status).toBe(401); expect(f.calls).toHaveLength(0); });
  it('keeps bearer authentication server-side and uses opaque HTTP-only sessions', async () => { const f = await fixture(); const { response, cookie } = await f.login(); expect(response.status).toBe(200); expect(response.headers.get('set-cookie')).toMatch(/HttpOnly/); expect(response.headers.get('set-cookie')).toMatch(/SameSite=Strict/); expect(cookie).not.toContain('owner-fixture-token'); const board = await fetch(f.base + '/api/board', { headers: { Cookie: cookie } }); expect(board.status).toBe(200); expect((await board.json()).ideas).toHaveLength(1); expect(f.calls.every(call => call.options.redirect === 'error')).toBe(true); });
  it('rejects cross-origin writes before backend access', async () => { const f = await fixture(); const response = await fetch(f.base + '/api/login', { method: 'POST', headers: { Origin: 'https://other.invalid', 'Content-Type': 'application/json' }, body: '{"token":"private"}' }); expect(response.status).toBe(403); expect(f.calls).toHaveLength(0); });
  it('checks the authoritative role for every mutation', async () => { const f = await fixture(); const { cookie } = await f.login('viewer-fixture-token'); const response = await fetch(f.base + '/api/ideas', { method: 'POST', headers: { Cookie: cookie, Origin: 'http://127.0.0.1:3800', 'Content-Type': 'application/json' }, body: JSON.stringify({ title: 'No write', spec: starterIdeas[0].spec, operation_key: 'key' }) }); expect(response.status).toBe(403); expect(f.records).toHaveLength(1); });
  it('will not forward arbitrary project or organization fields', async () => { const f = await fixture(); const { cookie } = await f.login(); const response = await fetch(f.base + '/api/ideas', { method: 'POST', headers: { Cookie: cookie, Origin: 'http://127.0.0.1:3800', 'Content-Type': 'application/json' }, body: JSON.stringify({ title: 'Bad scope', spec: starterIdeas[0].spec, operation_key: 'key', organization_id: 'other' }) }); expect(response.status).toBe(400); expect(f.records).toHaveLength(1); });
  it('bounds request bytes and returns a response without consuming unlimited input', async () => { const f = await fixture(); const response = await fetch(f.base + '/api/login', { method: 'POST', headers: { Origin: 'http://127.0.0.1:3800', 'Content-Type': 'application/json' }, body: JSON.stringify({ token: 'x'.repeat(25_000) }) }); expect(response.status).toBe(413); expect(f.calls).toHaveLength(0); });
  it('does not mislabel a database outage as invalid or expired credentials', async () => { const f = await fixture({ down: true }); const { response } = await f.login(); expect(response.status).toBe(503); expect(response.headers.get('set-cookie')).toBeNull(); expect(await response.text()).not.toContain('private-response'); });
  it('does not forward authentication across redirects', async () => { const f = await fixture({ redirect: true }); const { response } = await f.login(); expect(response.status).toBe(503); expect(f.calls).toHaveLength(1); expect(f.calls[0].options.redirect).toBe('error'); });
  it('revalidates sessions instead of retaining authority after an outage', async () => { const f = await fixture(); const { cookie } = await f.login(); f.offline(); expect((await fetch(f.base + '/api/board', { headers: { Cookie: cookie } })).status).toBe(503); });
  it('logout immediately invalidates the opaque browser session', async () => { const f = await fixture(); const { cookie } = await f.login(); const result = await fetch(f.base + '/api/logout', { method: 'POST', headers: { Cookie: cookie, Origin: 'http://127.0.0.1:3800' } }); expect(result.status).toBe(200); expect((await fetch(f.base + '/api/board', { headers: { Cookie: cookie } })).status).toBe(401); });
  it('rejects insecure remote origins and malformed project identifiers', () => { expect(() => createApp({ projectID: '../other' })).toThrow(); expect(() => createApp({ projectID: 'project', apiURL: 'http://remote.example' })).toThrow(); expect(() => createApp({ projectID: 'project', publicURL: 'https://user:password@studio.example' })).toThrow(); });
});
