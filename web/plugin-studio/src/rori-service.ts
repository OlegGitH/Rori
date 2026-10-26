import { ideaInput, implementationInput, researchInput, parseIdea, brief, implementationBrief, researchPrompt, parseResearch, workState, IDEA_SOURCE, WORK_SOURCE, RESEARCH_SOURCE, type Board, type Idea, type WorkRecord, type Run, type AlienTask, type Agent } from './domain';
export interface Transport { <T>(path: string, method?: string, body?: unknown, key?: string): Promise<T> }
export class AccessError extends Error { constructor(public status: number, message: string) { super(message) } }
export class SavedWorkError extends Error { constructor(public work_id: string, public status: number) { super('Task saved, but execution has not been confirmed. Retry from Agent work using the same saved task.') } }
export function pluginService(projectID: string, api: Transport) {
  async function save(record: Record<string, unknown>, key: string) { if (new TextEncoder().encode(JSON.stringify(record.brief)).length > 16000) throw new AccessError(400, 'Reduce the prompt or deployment details to fit the 16 KiB task brief.'); return api<WorkRecord>('/v1/work-items', 'POST', record, key); }
  async function work(id: string) {
    const record = await api<WorkRecord>('/v1/work-items/' + encodeURIComponent(id));
    if (record.project_id !== projectID) throw new AccessError(404, 'Not found');
    return record;
  }
  async function idea(id: string) { const parsed = parseIdea(await work(id)); if (!parsed) throw new AccessError(404, 'Not found'); return parsed; }
  async function createIdea(input: unknown) {
    const value = ideaInput.parse(input); const spec = { ...value.spec }; delete spec.source_run_id;
    return save({ kind: 'input', title: value.title, project_id: projectID, brief: brief(IDEA_SOURCE, '', '', JSON.stringify({ ...spec, origin: 'manual' })) }, 'plugin-idea:' + value.operation_key);
  }
  async function start(id: string) {
    const record = await work(id); if (![WORK_SOURCE, RESEARCH_SOURCE].includes(record.brief.source) || record.kind !== 'task') throw new AccessError(404, 'Not found');
    const metadata = JSON.parse(record.brief.content || '{}') as { lane?: string; agent_id?: string };
    if (metadata.lane === 'task_only') return { work_id: id, lane: 'task_only', status: 'saved' };
    try {
      if (metadata.lane === 'alien') {
        const agents = await api<Agent[]>('/v1/alien-agents'); const selected = agents.find(agent => agent.id === metadata.agent_id && agent.status === 'active' && agent.project_ids.includes(projectID)); if (!selected) throw new AccessError(409, 'Choose an active project collaborator');
        const result = await api<{ id: string }>('/v1/alien-tasks', 'POST', { agent_id: selected.id, project_id: projectID, work_id: record.id, title: record.title, instructions: record.brief.context, criteria: record.brief.criteria, collaborators: ['jarvis', 'engineering', 'critic'], operation_key: 'plugin-implementation:' + record.id });
        return { work_id: id, alien_task_id: result.id, lane: 'alien', status: 'queued' };
      }
      if (metadata.lane !== 'rori_plan') throw new AccessError(409, 'Unsupported execution lane');
      const run = await api<Run>('/v1/runs', 'POST', { work_id: record.id }, 'plugin-run:' + record.id);
      return { work_id: id, run_id: run.id, lane: 'rori_plan', status: run.status };
    } catch (error) { throw new SavedWorkError(id, error instanceof AccessError ? error.status : 503); }
  }
  async function implement(input: unknown) {
    const value = implementationInput.parse(input); const selected = await idea(value.idea_id);
    if (value.lane === 'alien') {
      const agents = await api<Agent[]>('/v1/alien-agents'); if (!agents.some(agent => agent.id === value.agent_id && agent.status === 'active' && agent.project_ids.includes(projectID))) throw new AccessError(409, 'Choose an active project collaborator');
    }
    const record = await save({ kind: 'task', title: ('Implement ' + selected.title).slice(0, 160), project_id: projectID, brief: implementationBrief(selected, value) }, 'plugin-implementation:' + value.operation_key);
    return start(record.id);
  }
  async function research(input: unknown) {
    const value = researchInput.parse(input);
    if (value.lane === 'alien') {
      const agents = await api<Agent[]>('/v1/alien-agents');
      if (!agents.some(agent => agent.id === value.agent_id && agent.status === 'active' && agent.project_ids.includes(projectID))) throw new AccessError(409, 'Choose an active project collaborator');
    }
    const metadata = value.lane === 'alien' ? { lane: value.lane, agent_id: value.agent_id } : { lane: value.lane };
    const record = await save({ kind: 'task', title: 'Research agent plugin opportunities', project_id: projectID, brief: brief(RESEARCH_SOURCE, 'Propose useful agent-plugin ideas with explicit uncertainty.', researchPrompt(value.goal), JSON.stringify(metadata), ['Return only the requested strict JSON object.', 'Distinguish observed evidence from model hypotheses; no invented demand metrics.', 'No implementation, external writes, deployment or acceptance.']) }, 'plugin-research:' + value.operation_key);
    return start(record.id);
  }
  async function importProposal(id: string, index: number, _operationKey: string) {
    const record = await work(id); if (record.brief.source !== RESEARCH_SOURCE || !record.run_id) throw new AccessError(404, 'Not found');
    const run = await api<Run>('/v1/runs/' + record.run_id); if (run.project_id !== projectID || run.status !== 'completed') throw new AccessError(409, 'Completed project research is required');
    const proposals = parseResearch(run.answer); const selected = proposals[index]; if (!selected) throw new AccessError(404, 'Not found');
    return save({ kind: 'input', title: selected.title, project_id: projectID, brief: brief(IDEA_SOURCE, '', '', JSON.stringify({ ...selected.spec, origin: 'ai_proposal', source_run_id: run.id })) }, 'plugin-proposal:' + record.id + ':' + index);
  }
  async function board(): Promise<Board> {
    const [project, agents, aliens, runs, usage] = await Promise.all([
      api<Board['project']>('/v1/projects/' + projectID), api<Agent[]>('/v1/alien-agents'), api<AlienTask[]>('/v1/alien-tasks'), api<Run[]>('/v1/runs?project_id=' + projectID + '&limit=100'), api<unknown>('/v1/projects/' + projectID + '/usage').catch(() => null),
    ]);
    const records: WorkRecord[] = []; let truncated = false;
    for (let offset = 0; offset < 500; offset += 100) { const rows = await api<WorkRecord[]>('/v1/work-items?project_id=' + projectID + '&limit=100&offset=' + offset); records.push(...rows.filter(row => row.project_id === projectID)); if (rows.length < 100) break; if (offset === 400) truncated = true; }
    const ideas = records.map(parseIdea).filter((item): item is Idea => item !== null);
    const contributions = records.filter(record => record.kind === 'task' && [WORK_SOURCE, RESEARCH_SOURCE].includes(record.brief.source)).map(record => {
      let metadata: { lane?: string; idea_id?: string } = {}; try { metadata = JSON.parse(record.brief.content || '{}') } catch {/* Unsafe old metadata does not become execution authority. */ }
      const run = runs.find(row => row.id === record.run_id && row.project_id === projectID) ?? null;
      const alien = aliens.find(row => row.work_id === record.id && row.project_id === projectID) ?? null;
      return { id: record.id, ref: record.ref, title: record.title, lane: alien ? 'alien' : metadata.lane ?? 'unknown', idea_id: metadata.idea_id, status: workState(record, run, alien), run, alien, run_unavailable: !!record.run_id && !run };
    });
    return { project, ideas, work: contributions, agents: agents.filter(agent => agent.status === 'active' && agent.project_ids.includes(projectID)), usage, truncated, checked_at: new Date().toISOString() };
  }
  return { board, createIdea, implement, research, start, importProposal };
}
