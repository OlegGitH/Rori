import { describe, it, expect } from 'vitest';
import { pluginService, AccessError, type Transport } from '../src/rori-service';
import { IDEA_SOURCE, RESEARCH_SOURCE, type WorkRecord, type Agent, type AlienTask, type Run } from '../src/domain';
import { starterIdeas } from '../src/starters';
function fixture() {
  const records: WorkRecord[] = [{ id: 'idea-one', ref: 'WRK-1', kind: 'input', title: starterIdeas[0].title, project_id: 'project', run_id: null, status: 'saved', created_at: '2026-10-21', brief: { source: IDEA_SOURCE, content: JSON.stringify(starterIdeas[0].spec), context: '' } }];
  const agents: Agent[] = [{ id: 'agent', name: 'Declared collaborator', status: 'active', project_ids: ['project'], runtime: 'manual', model: 'declared' }]; const tasks: AlienTask[] = []; const runs: Run[] = []; const writes: Array<{ path: string; body: unknown; key?: string }> = []; const operations = new Map<string, WorkRecord>(); let failRun = false;
  const api: Transport = async<T>(path: string, method = 'GET', body?: unknown, key?: string): Promise<T> => {
    const input = body as Record<string, unknown>;
    if (method === 'POST') {
      writes.push({ path, body, key });
      if (path === '/v1/work-items') {
        if (key && operations.has(key)) { const previous = operations.get(key)!; if (JSON.stringify(previous.brief) !== JSON.stringify(input.brief)) throw new AccessError(409, 'Changed operation'); return previous as T; }
        const record = { ...input, id: 'work-' + records.length, ref: 'WRK-' + records.length, status: 'saved', run_id: null, created_at: 'now' } as unknown as WorkRecord; records.push(record); if (key) operations.set(key, record); return record as T;
      }
      if (path === '/v1/runs') { if (failRun) throw new AccessError(503, 'Unavailable'); const existing = runs.find(run => run.id === 'run-' + input.work_id); if (existing) return existing as T; const run = { id: 'run-' + input.work_id, project_id: 'project', status: 'queued', answer: '', error: '' }; runs.push(run); records.find(record => record.id === input.work_id)!.run_id = run.id; return run as T; }
      if (path === '/v1/alien-tasks') { const previous = tasks.find(task => task.work_id === input.work_id); if (previous) return { id: previous.id } as T; const task = { ...input, id: 'alien-' + tasks.length, ref: 'ALT-' + tasks.length, status: 'queued' } as unknown as AlienTask; tasks.push(task); return { id: task.id } as T; }
    }
    if (path.startsWith('/v1/work-items/')) { const record = records.find(record => record.id === path.split('/').at(-1)); if (!record) throw new AccessError(404, 'Not found'); return record as T; }
    if (path.startsWith('/v1/work-items?')) return records as T;
    if (path === '/v1/alien-agents') return agents as T;
    if (path === '/v1/alien-tasks') return tasks as T;
    if (path.startsWith('/v1/runs?')) return runs as T;
    if (path.startsWith('/v1/runs/')) return runs.find(run => run.id === path.split('/').at(-1)) as T;
    if (path === '/v1/projects/project') return { id: 'project', ref: 'PRJ-1', title: 'Plugin project', version: '0.1.0' } as T;
    if (path.endsWith('/usage')) return { totals: { total_tokens: 0 } } as T;
    throw new AccessError(404, 'Not found');
  };
  return { records, agents, tasks, runs, writes, api, service: pluginService('project', api), failRuns: () => { failRun = true }, restoreRuns: () => { failRun = false } };
}
const implementation = { idea_id: 'idea-one', prompt: 'Exact implementation request', repository: '', workspace: '', lane: 'task_only' as const, operation_key: 'operation' };
describe('real Rori work orchestration contract', () => {
  it('task-only creates a durable brief and does not invoke a model or Alien runtime', async () => { const f = fixture(); const out = await f.service.implement(implementation); expect(out.status).toBe('saved'); expect(f.writes.map(write => write.path)).toEqual(['/v1/work-items']); expect(f.records[1].project_id).toBe('project'); expect(f.records[1].brief.context).toContain(implementation.prompt); });
  it('retries creation and run submission with stable operation identities', async () => { const f = fixture(); const body = { ...implementation, lane: 'rori_plan' as const }; const one = await f.service.implement(body), two = await f.service.implement(body); expect(two).toEqual(one); expect(f.records).toHaveLength(2); expect(f.runs).toHaveLength(1); expect(f.writes.filter(write => write.path === '/v1/runs').map(write => write.key)).toEqual(['plugin-run:work-1', 'plugin-run:work-1']); });
  it('preserves saved work when admission fails, and recovers without another task', async () => { const f = fixture(); f.failRuns(); await expect(f.service.implement({ ...implementation, lane: 'rori_plan' })).rejects.toMatchObject({ work_id: 'work-1', status: 503 }); expect(f.records).toHaveLength(2); f.restoreRuns(); expect((await f.service.start('work-1')).run_id).toBe('run-work-1'); expect(f.records).toHaveLength(2); });
  it('does not execute a task-only brief when retry is requested', async () => { const f = fixture(); const saved = await f.service.implement(implementation); await f.service.start(saved.work_id); expect(f.runs).toHaveLength(0); expect(f.tasks).toHaveLength(0); });
  it('rejects cross-project idea and saved-task identifiers', async () => { const f = fixture(); f.records[0].project_id = 'other'; await expect(f.service.implement(implementation)).rejects.toMatchObject({ status: 404 }); await expect(f.service.start('idea-one')).rejects.toMatchObject({ status: 404 }); expect(f.writes).toHaveLength(0); });
  it('rejects inactive or foreign collaborators before writing work', async () => { const f = fixture(); f.agents[0].project_ids = ['other']; await expect(f.service.implement({ ...implementation, lane: 'alien', agent_id: 'agent' })).rejects.toMatchObject({ status: 409 }); expect(f.writes).toHaveLength(0); });
  it('queues an Alien handoff without claiming it started a worker', async () => { const f = fixture(); const out = await f.service.implement({ ...implementation, lane: 'alien', agent_id: 'agent' }); expect(out).toMatchObject({ lane: 'alien', status: 'queued' }); expect(f.runs).toHaveLength(0); expect(f.tasks).toHaveLength(1); expect(f.tasks[0].work_id).toBe('work-1'); });
  it('ordinary idea intake cannot forge AI provenance', async () => { const f = fixture(); await f.service.createIdea({ title: 'Custom idea', spec: { ...starterIdeas[0].spec, origin: 'ai_proposal', source_run_id: 'forged-run' }, operation_key: 'idea-key' }); const spec = JSON.parse(f.records[1].brief.content); expect(spec.origin).toBe('manual'); expect(spec.source_run_id).toBeUndefined(); });
  it('research is an explicit saved Rori run, not an invented live-search result', async () => { const f = fixture(); await f.service.research({ goal: 'Research narrow useful project plugins', operation_key: 'research' }); expect(f.records[1].brief.source).toBe(RESEARCH_SOURCE); expect(f.records[1].brief.context).toContain('Do not invent current demand'); expect(f.runs).toHaveLength(1); });
  it('subscription research freezes an explicit guest and retries without API submission or duplicates', async () => {
    const f = fixture(); const request = { goal: 'Research with my signed-in Codex session', operation_key: 'subscription-research', lane: 'alien', agent_id: 'agent' };
    const first = await f.service.research(request), retry = await f.service.research(request);
    expect(first).toEqual(retry); expect(first).toMatchObject({ lane: 'alien', status: 'queued' });
    expect(f.records).toHaveLength(2); expect(f.tasks).toHaveLength(1); expect(f.runs).toHaveLength(0);
    expect(f.writes.some(write => write.path === '/v1/runs')).toBe(false);
    expect(JSON.parse(f.records[1].brief.content)).toEqual({ lane: 'alien', agent_id: 'agent' });
    expect(f.tasks[0]).toMatchObject({ work_id: f.records[1].id, project_id: 'project', agent_id: 'agent' });
  });
  it('research rejects missing, foreign or suspended guests before saving or spending', async () => {
    for (const state of ['missing', 'foreign', 'suspended']) {
      const f = fixture(); const input = { goal: 'Bounded research', operation_key: state, lane: 'alien', agent_id: state === 'missing' ? undefined : 'agent' };
      if (state === 'foreign') f.agents[0].project_ids = ['other'];
      if (state === 'suspended') f.agents[0].status = 'suspended';
      await expect(f.service.research(input)).rejects.toThrow(); expect(f.writes).toHaveLength(0);
    }
  });
  it('saved Alien research cannot silently fall back to API when its guest loses access', async () => {
    const f = fixture(); await f.service.research({ goal: 'Bounded research', operation_key: 'research', lane: 'alien', agent_id: 'agent' });
    f.agents[0].status = 'suspended'; await expect(f.service.start('work-1')).rejects.toMatchObject({ work_id: 'work-1', status: 409 });
    expect(f.runs).toHaveLength(0); expect(f.tasks).toHaveLength(1);
  });
  it('unknown saved research lanes cannot authorize an API fallback', async () => {
    const f = fixture(); await f.service.research({ goal: 'Bounded research', operation_key: 'research', lane: 'alien', agent_id: 'agent' });
    f.records[1].brief.content = JSON.stringify({ lane: 'unsupported' });
    await expect(f.service.start('work-1')).rejects.toMatchObject({ work_id: 'work-1', status: 409 }); expect(f.runs).toHaveLength(0);
  });
  it('a linked Alien continuation displays its real lane while retaining the failed native history', async () => {
    const f = fixture(); await f.service.research({ goal: 'Existing research', operation_key: 'research' }); f.runs[0].status = 'failed';
    f.tasks.push({ id: 'continuation', ref: 'ALT-5', work_id: 'work-1', project_id: 'project', agent_id: 'agent', status: 'awaiting_review' });
    const item = (await f.service.board()).work[0]; expect(item.lane).toBe('alien'); expect(item.status).toBe('awaiting_review'); expect(item.run?.status).toBe('failed');
  });
  it('imports only stored completed research in the same project', async () => { const f = fixture(); await f.service.research({ goal: 'Research plugins', operation_key: 'research' }); await expect(f.service.importProposal('work-1', 0, 'import')).rejects.toMatchObject({ status: 409 }); f.runs[0].status = 'completed'; f.runs[0].answer = JSON.stringify({ ideas: [starterIdeas[0]] }); await f.service.importProposal('work-1', 0, 'import'); const spec = JSON.parse(f.records[2].brief.content); expect(spec).toMatchObject({ origin: 'ai_proposal', source_run_id: f.runs[0].id }); f.runs[0].project_id = 'other'; await expect(f.service.importProposal('work-1', 0, 'other')).rejects.toMatchObject({ status: 409 }); });
  it('renders plan completion as plan-ready and filters foreign records', async () => { const f = fixture(); await f.service.implement({ ...implementation, lane: 'rori_plan' }); f.runs[0].status = 'completed'; f.records.push({ ...f.records[0], id: 'foreign', project_id: 'other' }); const board = await f.service.board(); expect(board.ideas).toHaveLength(1); expect(board.work[0].status).toBe('plan_ready'); expect(board.agents).toHaveLength(1); });
  it('bounds generated briefs before persistence', async () => { const f = fixture(); const spec = { ...starterIdeas[0].spec, prompt: 'x'.repeat(4500), problem: 'x'.repeat(1600), outcome: 'x'.repeat(1600), anticipated_value: 'x'.repeat(1600), demand_evidence: 'x'.repeat(1600), capabilities: Array(8).fill('x'.repeat(200)), permissions: Array(10).fill('x'.repeat(200)) }; await expect(f.service.createIdea({ title: 'Oversized', spec, operation_key: 'oversized' })).rejects.toMatchObject({ status: 400 }); expect(f.writes).toHaveLength(0); });
});
