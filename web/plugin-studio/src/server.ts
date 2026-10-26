import http from 'node:http';
import { readFileSync, existsSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { randomBytes } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { z } from 'zod';
import { pluginService, AccessError, SavedWorkError, type Transport } from './rori-service';
import { reference, operation, type Identity } from './domain';
export const VERSION = '0.1.2';
function origin(value: string) { const url = new URL(value); if (url.username || url.password || url.search || url.hash || !['', '/'].includes(url.pathname) || !['http:', 'https:'].includes(url.protocol) || url.protocol === 'http:' && !['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname)) throw Error('Configure a secure origin'); return url.origin; }
async function bounded(stream: AsyncIterable<Uint8Array>, maximum: number) { let count = 0; const parts: Buffer[] = []; for await (const chunk of stream) { count += chunk.length; if (count > maximum) throw new AccessError(413, 'Input too large'); parts.push(Buffer.from(chunk)); } return Buffer.concat(parts).toString('utf8'); }
interface Options { projectID: string; apiURL?: string; publicURL?: string; controlURL?: string; directory?: string; fetcher?: typeof fetch }
export function createApp({ projectID, apiURL = 'http://127.0.0.1:8080', publicURL = 'http://127.0.0.1:3800', controlURL = 'http://127.0.0.1:3000', directory = fileURLToPath(new URL('./public/', import.meta.url)), fetcher = fetch }: Options) {
  reference.parse(projectID); const base = origin(apiURL), site = origin(publicURL), control = origin(controlURL);
  const sessions = new Map<string, { token: string; until: number }>(); const attempts = new Map<string, { count: number; until: number }>();
  const shortTokens = [site, base].every(value => ['127.0.0.1', 'localhost', '[::1]'].includes(new URL(value).hostname));
  const secure = site.startsWith('https:'); const cookie = (id: string, seconds: number) => `rori_plugin_session=${id}; Path=/; HttpOnly; SameSite=Strict; Max-Age=${seconds}${secure ? '; Secure' : ''}`;
  return http.createServer(async (req, res) => {
    function send(status: number, data: unknown, type = 'application/json; charset=utf-8') {
      res.writeHead(status, { 'Content-Type': type, 'Cache-Control': 'private, no-store', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin', 'Content-Security-Policy': "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'" }); res.end(type.startsWith('application/json') ? JSON.stringify(data) : data as string | Buffer);
    }
    try {
      const path = new URL(req.url ?? '/', 'http://localhost').pathname;
      if (/%2f|%5c|%2e|\\|\.\./i.test(req.url ?? '')) throw new AccessError(404, 'Not found');
      if (path === '/health' && req.method === 'GET') { send(200, { application: 'agent-plugin-studio', version: VERSION, status: 'serving' }); return; }
      if (!['GET', 'HEAD'].includes(req.method ?? 'GET') && req.headers.origin !== site) throw new AccessError(403, 'Invalid origin');
      if (['/app.js', '/styles.css'].includes(path) && req.method === 'GET') {
        send(200, await readFile(resolve(directory, path.slice(1))), path.endsWith('.js') ? 'text/javascript; charset=utf-8' : 'text/css; charset=utf-8'); return;
      }
      if ((path === '/' || path === '/login') && req.method === 'GET') { send(200, await readFile(resolve(directory, 'index.html')), 'text/html; charset=utf-8'); return; }
      function transport(token: string): Transport {        
return async<T>(target: string, method = 'GET', body?: unknown, key?: string) => {
          const response = await fetcher(base + target, { method, body: body === undefined ? undefined : JSON.stringify(body), cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(15_000), headers: { Authorization: 'Bearer ' + token, Accept: 'application/json', ...(body === undefined ? {} : { 'Content-Type': 'application/json' }), ...(key ? { 'Idempotency-Key': key } : {}) } });
          if (response.status >= 300 && response.status < 400) throw new AccessError(503, 'Backend redirect rejected');
          if (!response.ok) { const retry = response.headers.get('Retry-After'); if (retry && /^\d+$/.test(retry)) res.setHeader('Retry-After', retry); throw new AccessError(response.status, [401, 403, 404].includes(response.status) ? 'Identity or project access is unavailable' : response.status === 429 ? 'Rori is rate limited. Try again later.' : 'Rori is unavailable. Saved work remains in PostgreSQL.'); }
          if (response.status === 204) return undefined as T;
          let raw: string; try { raw = await bounded(response.body as unknown as AsyncIterable<Uint8Array>, 8 * 1024 * 1024) } catch { throw new AccessError(503, 'Backend response unavailable or too large') } return JSON.parse(raw) as T;
        };      
}
      async function authenticate(token: string) { const api = transport(token); const identity = await api<Identity>('/v1/auth/me'); await api('/v1/projects/' + projectID + '/site-access'); return { identity, api }; }
      async function body() { if ((req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase() !== 'application/json') throw new AccessError(415, 'JSON required'); return JSON.parse(await bounded(req.iterator({ destroyOnReturn: false }), 20_000)); }
      if (path === '/api/login' && req.method === 'POST') {
        const now = Date.now(), ip = req.socket.remoteAddress ?? 'local'; for (const [key, value] of attempts) if (value.until < now) attempts.delete(key);
        const entry = attempts.get(ip) ?? { count: 0, until: now + 60_000 }; entry.count++; attempts.set(ip, entry); if (attempts.size > 1000) attempts.delete(attempts.keys().next().value!);
        if (entry.count > 10) { res.setHeader('Retry-After', '60'); throw new AccessError(429, 'Too many sign-in attempts'); }
        const input = z.object({ token: z.string().min(4).max(2048) }).strict().parse(await body()); const token = input.token.trim(); if (!/^[\x21-\x7e]+$/.test(token) || (!shortTokens && token.length < 16)) throw new AccessError(401, 'Invalid token');
        await authenticate(token); for (const [id, saved] of sessions) if (saved.until < now) sessions.delete(id); if (sessions.size >= 500) sessions.delete(sessions.keys().next().value!);
        const id = randomBytes(32).toString('hex'); sessions.set(id, { token, until: now + 8 * 3600_000 }); res.setHeader('Set-Cookie', cookie(id, 8 * 3600)); send(200, { ok: true }); return;
      }
      const id = (req.headers.cookie ?? '').split(';').map(part => part.trim()).find(part => part.startsWith('rori_plugin_session='))?.split('=')[1] ?? '';
      const session = sessions.get(id); if (!session || session.until <= Date.now()) { if (session) sessions.delete(id); throw new AccessError(401, 'Sign in to your project'); }
      if (path === '/api/logout' && req.method === 'POST') { sessions.delete(id); res.setHeader('Set-Cookie', cookie('', 0)); send(200, { ok: true }); return; }
      const { identity, api } = await authenticate(session.token); const service = pluginService(projectID, api);
      if (path === '/api/session' && req.method === 'GET') { send(200, { identity, control_url: control, project_id: projectID, version: VERSION }); return; }
      if (path === '/api/board' && req.method === 'GET') { send(200, await service.board()); return; }
      if (req.method !== 'POST') throw new AccessError(404, 'Not found');
      if (!['admin', 'operator'].includes(identity.role)) throw new AccessError(403, 'Operator access required');
      const input = await body();
      if (path === '/api/ideas') { send(201, await service.createIdea(input)); return; }
      if (path === '/api/implement') { send(202, await service.implement(input)); return; }
      if (path === '/api/research') { send(202, await service.research(input)); return; }
      if (path === '/api/start') { const value = z.object({ work_id: reference }).strict().parse(input); send(202, await service.start(value.work_id)); return; }
      if (path === '/api/import') { const value = z.object({ work_id: reference, index: z.number().int().min(0).max(5), operation_key: operation }).strict().parse(input); send(201, await service.importProposal(value.work_id, value.index, value.operation_key)); return; }
      throw new AccessError(404, 'Not found');
    } catch (error) {
      if (error instanceof SavedWorkError) { send(error.status, { error: error.message, work_id: error.work_id, saved: true }); return; }
      if (error instanceof AccessError) { if (error.status === 413) res.setHeader('Connection', 'close'); send(error.status, { error: error.message }); return; }
      if (error instanceof z.ZodError || error instanceof SyntaxError) { send(400, { error: 'Check the required fields, limits and JSON format.' }); return; }
      send(503, { error: 'Project connection unavailable. Your saved records remain in Rori.' });
    }
  });
}
if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const envFile = fileURLToPath(new URL('../.env.local', import.meta.url));
  if (existsSync(envFile)) for (const line of readFileSync(envFile, 'utf8').split('\n')) { const index = line.indexOf('='); if (index < 0) continue; const key = line.slice(0, index).trim(); if (['PLUGIN_PROJECT_ID', 'JARVIS_API_URL', 'JARVIS_CONTROL_URL', 'PLUGIN_PUBLIC_URL', 'PORT', 'HOST'].includes(key) && process.env[key] === undefined) process.env[key] = line.slice(index + 1).trim(); }
  const server = createApp({ projectID: process.env.PLUGIN_PROJECT_ID ?? '', apiURL: process.env.JARVIS_API_URL, controlURL: process.env.JARVIS_CONTROL_URL, publicURL: process.env.PLUGIN_PUBLIC_URL }); server.listen(Number(process.env.PORT ?? 3800), process.env.HOST ?? '127.0.0.1');
  for (const signal of ['SIGTERM', 'SIGINT'] as const) process.on(signal, () => { server.close(() => process.exit(0)); setTimeout(() => process.exit(1), 10_000).unref(); });
}
