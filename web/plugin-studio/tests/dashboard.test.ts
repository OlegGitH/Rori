import { describe, it, expect } from 'vitest';
import { awaitingReview, pluginPipeline } from '../src/dashboard';
import type { Board, PluginWork } from '../src/domain';

const work = (idea_id: string | undefined, status: string) => ({ id: `${idea_id}-${status}`, ref: '', title: '', status, lane: 'rori_plan', idea_id, run: null, alien: null, run_unavailable: false }) as PluginWork;
const board = (items: PluginWork[]) => ({ ideas: ['a', 'b', 'c', 'd', 'e'].map(id => ({ id })), work: items }) as unknown as Board;

describe('plugin pipeline', () => {
  it('places each idea at the furthest stage its work proves', () => {
    const stages = pluginPipeline(board([work('a', 'running'), work('b', 'plan_ready'), work('c', 'saved'), work('c', 'handoff_accepted'), work(undefined, 'awaiting_review')]));
    expect(stages.map(s => [s.key, s.count])).toEqual([['idea', 2], ['tasked', 1], ['review', 1], ['accepted', 1]]);
  });

  it('counts every plan or handoff waiting for review, including research', () => {
    expect(awaitingReview(board([work('a', 'plan_ready'), work(undefined, 'awaiting_review'), work('b', 'running')]))).toBe(2);
  });
});
