export const VERSION = '0.1.0';
const kinds = ['serving', 'backend', 'provider'];
// Conservative IPv4-only policy: IPv6 and special/private/documentation ranges fail closed.
function publicAddress(ip) {
  if (typeof ip !== 'string' || !/^\d+\.\d+\.\d+\.\d+$/.test(ip)) return false;
  const p = ip.split('.').map(Number);
  if (p.some((n, i) => n > 255 || String(n) !== ip.split('.')[i])) return false;
  const [a,b,c] = p;
  return !(a === 0 || a === 10 || a === 127 || a >= 224 ||
    (a === 100 && b >= 64 && b <= 127) || (a === 169 && b === 254) ||
    (a === 172 && b >= 16 && b <= 31) || (a === 192 && (b === 168 || b === 0 || (b === 88 && c === 99))) ||
    (a === 198 && (b === 18 || b === 19 || (b === 51 && c === 100))) ||
    (a === 203 && b === 0 && c === 113));
}
const fail = code => { throw new Error(code); };
/** No default network implementation. See README for mandatory adapter guarantees. */
export async function observe(config, {resolve, request, now = () => new Date()} = {}) {
  if (!config || typeof config.projectId !== 'string' || !config.projectId.trim() || config.projectId.length > 128 ||
      !Array.isArray(config.targets) || config.targets.length > 16 ||
      !Array.isArray(config.allowedOrigins) || config.allowedOrigins.length > 32 ||
      typeof request !== 'function' || typeof resolve !== 'function') throw new Error('invalid_config');
  const timeoutMs = config.timeoutMs ?? 2000;
  const maxBytes = config.maxBytes ?? 8192;
  if (!Number.isInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 10000 ||
      !Number.isInteger(maxBytes) || maxBytes < 1 || maxBytes > 65536) throw new Error('invalid_bounds');
  const origins = new Set(config.allowedOrigins.map(value => {
    const u = new URL(value);
    if (u.protocol !== 'https:' || u.username || u.password || u.origin !== value) throw new Error('invalid_origin');
    return value;
  }));
  const ids = new Set();
  // Snapshot only known fields; caller mutations cannot expand authority during awaits.
  const targets = config.targets.map(t => {
    if (!t || typeof t.id !== 'string' || !t.id || t.id.length > 128 || ids.has(t.id) || !kinds.includes(t.kind) || typeof t.url !== 'string' || t.url.length > 2048) throw new Error('invalid_target');
    ids.add(t.id);
    return {id:t.id, kind:t.kind, url:t.url};
  });
  const projectId = config.projectId;
  const observations = [];
  for (const target of targets) {
    const startedAt = now().toISOString();
    const controller = new AbortController();
    let timer;
    let status = 'unknown', code = 'unobserved', httpStatus;
    try {
      const operation = async () => {
        let url;
        try { url = new URL(target.url); } catch { fail('invalid_url'); }
        if (url.protocol !== 'https:' || url.username || url.password || url.hash || url.search || (url.port && url.port !== '443')) fail('unsafe_url');
        if (!origins.has(url.origin)) fail('origin_denied');
        const addresses = await resolve(url.hostname, {signal:controller.signal});
        if (controller.signal.aborted) fail('timeout');
        if (!Array.isArray(addresses) || addresses.length < 1 || addresses.length > 16 || !addresses.every(publicAddress)) fail('unsafe_address');
        const r = await request(Object.freeze({url:url.href, method:'GET', redirect:'error', signal:controller.signal,
          addresses:Object.freeze([...addresses]), maxBytes}));
        if (controller.signal.aborted) fail('timeout');
        if (!r || !Number.isInteger(r.status) || r.status < 100 || r.status > 599) fail('malformed_response');
        httpStatus = r.status;
        if (r.redirected !== false || r.url !== url.href || (r.status >= 300 && r.status < 400)) fail('redirect_refused');
        if (typeof r.body !== 'string' || new TextEncoder().encode(r.body).length > maxBytes) fail('malformed_response');
        if (r.status === 401 || r.status === 403) fail('auth_failed');
        if (r.status < 200 || r.status >= 300) fail('http_failed');
        if (target.kind !== 'serving') {
          let body;
          try { body = JSON.parse(r.body); } catch { fail('malformed_response'); }
          if (!body || body.schemaVersion !== 1 || typeof body.authenticated !== 'boolean' || typeof body.ready !== 'boolean') fail('malformed_response');
          if (!body.authenticated) fail('auth_failed');
          if (!body.ready) fail('not_ready');
        }
        return true;
      };
      await Promise.race([operation(), new Promise((_, reject) => {
        timer = setTimeout(() => { controller.abort(); reject(new Error('timeout')); }, timeoutMs);
      })]);
      status = 'healthy'; code = target.kind === 'serving' ? 'http_serving' : 'authenticated_ready';
    } catch (error) {
      const known = ['invalid_url','unsafe_url','origin_denied','unsafe_address','timeout','malformed_response','redirect_refused','auth_failed','http_failed','not_ready'];
      code = known.includes(error?.message) ? error.message : 'transport_failed';
      status = ['auth_failed','http_failed','not_ready'].includes(code) ? 'unhealthy' : 'unknown';
    } finally { clearTimeout(timer); controller.abort(); }
    observations.push({targetId:target.id, kind:target.kind, startedAt, observedAt:now().toISOString(), status, code, ...(httpStatus === undefined ? {} : {httpStatus})});
  }
  return {schemaVersion:1, pluginVersion:VERSION, projectId, observedAt:now().toISOString(), observations,
    dependencies:Object.fromEntries(['backend','provider'].map(kind => [kind, observations.some(o => o.kind === kind) ? 'see_observations' : 'unobserved']))};
}
