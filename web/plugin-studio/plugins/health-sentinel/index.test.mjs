import {test} from 'node:test';
import assert from 'node:assert/strict';
import {observe} from './index.mjs';
const config = (extra = {}) => ({projectId:'project-fixture',allowedOrigins:['https://health.example'],targets:[{id:'web',kind:'serving',url:'https://health.example/health'}],...extra});
const response = (extra = {}) => ({status:200,redirected:false,url:'https://health.example/health',body:'{}',...extra});
const run = async (c = config(), request = async () => response(), resolve = async () => ['8.8.8.8']) => observe(c,{request,resolve,now:() => new Date('2026-10-21T12:00:00Z')});
const code = async (...args) => (await run(...args)).observations[0].code;
test('serving evidence is timestamped and never implies backend or provider readiness', async () => {
  const r = await run();
  assert.equal(r.observations[0].status,'healthy');
  assert.equal(r.observations[0].observedAt,'2026-10-21T12:00:00.000Z');
  assert.deepEqual(r.dependencies,{backend:'unobserved',provider:'unobserved'});
});
test('request contract pins addresses and enforces GET, byte cap and redirect refusal', async () => {
  await run(config(), async req => {
    assert.equal(req.method,'GET'); assert.equal(req.redirect,'error');
    assert.equal(req.maxBytes,8192); assert.deepEqual(req.addresses,['8.8.8.8']);
    assert.equal(req.signal.aborted,false); return response();
  });
});
test('allowlist denial makes no DNS or request call', async () => {
  const forbidden = () => { assert.fail('transport invoked'); };
  assert.equal(await code(config({allowedOrigins:[]}),forbidden,forbidden),'origin_denied');
});
test('credentials, query strings, fragments, plain HTTP and nonstandard ports are refused', async () => {
  for (const url of ['https://name:pass@health.example/health','https://health.example/health?token=x','https://health.example/health#x','http://health.example/health','https://health.example:444/health']) {
    assert.equal(await code(config({targets:[{id:'x',kind:'serving',url}]}),() => assert.fail('request invoked')),'unsafe_url');
  }
});
test('private, mixed, metadata, IPv6 and malformed addresses fail closed', async () => {
  for (const addresses of [['127.0.0.1'],['169.254.169.254'],['10.0.0.1'],['8.8.8.8','192.168.1.1'],['::1'],['999.1.1.1'],[]]) {
    assert.equal(await code(config(),() => assert.fail('request invoked'),async () => addresses),'unsafe_address');
  }
});
test('all redirects and unexpected effective URLs are refused', async () => {
  for (const r of [{status:302},{redirected:true},{url:'https://elsewhere.example/'},{redirected:undefined}]) {
    assert.equal(await code(config(),async () => response(r)),'redirect_refused');
  }
});
test('malformed and oversized response bodies are rejected', async () => {
  for (const r of [{status:'200'},{body:{}},{body:'x'.repeat(8193)}]) assert.equal(await code(config(),async () => response(r)),'malformed_response');
});
test('failed HTTP auth is unhealthy', async () => {
  for (const status of [401,403]) {
    const r = await run(config(),async () => response({status}));
    assert.equal(r.observations[0].code,'auth_failed'); assert.equal(r.observations[0].status,'unhealthy');
  }
});
test('readiness requires explicit versioned authenticated contract; recorded online flag is insufficient', async () => {
  const c = config({targets:[{id:'api',kind:'backend',url:'https://health.example/health'}]});
  for (const body of ['not json','null','{"online":true}','{"schemaVersion":1,"authenticated":true}']) assert.equal(await code(c,async () => response({body})),'malformed_response');
  assert.equal(await code(c,async () => response({body:JSON.stringify({schemaVersion:1,authenticated:false,ready:true})})),'auth_failed');
  assert.equal(await code(c,async () => response({body:JSON.stringify({schemaVersion:1,authenticated:true,ready:false})})),'not_ready');
  assert.equal(await code(c,async () => response({body:JSON.stringify({schemaVersion:1,authenticated:true,ready:true})})),'authenticated_ready');
});
test('timeout bounds uncooperative request and aborts signal', async () => {
  let signal;
  assert.equal(await code(config({timeoutMs:5}),req => { signal=req.signal; return new Promise(() => {}); }),'timeout');
  assert.equal(signal.aborted,true);
});
test('DNS timeout prevents late transport invocation', async () => {
  let finish;
  const pending = code(config({timeoutMs:5}),() => assert.fail('late request'),() => new Promise(r => { finish=r; }));
  assert.equal(await pending,'timeout'); finish(['8.8.8.8']);
  await new Promise(r => setImmediate(r));
});
test('transport failures are sanitized; request count bounded; no retries', async () => {
  let count=0;
  const r = await run(config(),async () => { count++; throw new Error('sensitive adapter detail'); });
  assert.equal(count,1); assert.equal(r.observations[0].code,'transport_failed');
  assert.ok(!JSON.stringify(r).includes('sensitive'));
  await assert.rejects(run(config({targets:Array.from({length:17},(_,i)=>({id:String(i),kind:'serving'}))})),/invalid_config/);
  await assert.rejects(run(config({timeoutMs:10001})),/invalid_bounds/);
  await assert.rejects(run(config({targets:[{id:'a',kind:'serving'},{id:'a',kind:'provider'}]})),/invalid_target/);
});
