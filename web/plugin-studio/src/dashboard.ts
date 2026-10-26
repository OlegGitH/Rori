import type { Board } from './domain';

export type PluginStage = { key: 'idea' | 'tasked' | 'review' | 'accepted'; label: string; count: number };

const reviewStates = new Set(['plan_ready', 'awaiting_review']);

// Each idea sits at the furthest stage its tracked work proves. Release is not
// recorded by the studio, so it is never inferred from these stages.
export function pluginPipeline(board: Board): PluginStage[] {
  const stageOf = (id: string): PluginStage['key'] => {
    const work = board.work.filter(item => item.idea_id === id);
    if (work.some(item => item.status === 'handoff_accepted')) return 'accepted';
    if (work.some(item => reviewStates.has(item.status))) return 'review';
    return work.length ? 'tasked' : 'idea';
  };
  const counts = { idea: 0, tasked: 0, review: 0, accepted: 0 };
  for (const idea of board.ideas) counts[stageOf(idea.id)]++;
  return [
    { key: 'idea', label: 'ideas only', count: counts.idea },
    { key: 'tasked', label: 'tasked', count: counts.tasked },
    { key: 'review', label: 'in review', count: counts.review },
    { key: 'accepted', label: 'accepted', count: counts.accepted },
  ];
}

// Work waiting on the owner: plans and Alien handoffs ready for review.
export function awaitingReview(board: Board) {
  return board.work.filter(item => reviewStates.has(item.status)).length;
}
