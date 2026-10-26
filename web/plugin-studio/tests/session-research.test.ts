import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';
import { parseResearch } from '../src/domain';
import { starterIdeas } from '../src/starters';

it('keeps recovered research schema-valid and unaccepted without attributing it to the failed native run', () => {
  const raw = readFileSync(new URL('../research/session-recovery-20261022/proposals.json', import.meta.url), 'utf8');
  const ideas = parseResearch(raw);
  expect(ideas).toHaveLength(6);
  expect(new Set(ideas.map(idea => idea.title)).size).toBe(6);
  for (const { title, spec } of ideas) {
    expect(starterIdeas.some(starter => starter.title === title)).toBe(false);
    expect(spec.origin).toBe('ai_proposal');
    expect(spec.confidence).toBeNull();
    expect(spec).not.toHaveProperty('source_run_id');
    expect(spec.demand_evidence).toContain('unverified model knowledge');
    expect(spec.deployment.target).toBe('local');
  }
  // Acceptance metadata is not part of research input, even if an otherwise valid proposal supplies it.
  const withAcceptance = JSON.parse(raw);
  withAcceptance.ideas[0].spec.accepted = true;
  expect(() => parseResearch(JSON.stringify(withAcceptance))).toThrow();
});

it('keeps the independent review corrections in the portable proposal records', () => {
  const ideas = parseResearch(readFileSync(new URL('../research/session-recovery-20261022/proposals.json', import.meta.url), 'utf8'));
  for (const { spec } of ideas) {
    expect(spec.demand_evidence).toContain('ALT-000055');
    expect(spec.demand_evidence).toContain('ALT-000058');
    expect(spec.demand_evidence).toContain('ALT-000056');
    expect(spec.deployment.rollback).toContain('superseded');
    expect(spec.deployment.rollback).toContain('digest');
  }
  for (const state of ['fresh_healthy', 'fresh_unhealthy', 'stale', 'conflicting', 'unknown', 'unobserved']) expect(ideas[0].spec.prompt).toContain(state);
  expect(ideas[0].spec.prompt).toContain('schemaVersion 1');
  expect(ideas[1].spec.effort).toBe('medium');
  expect(ideas[1].spec.prompt).toContain('Before any read');
  expect(ideas[1].spec.prompt).toContain('never file contents');
  expect(ideas[1].spec.permissions.join(' ')).toContain('deny .env*');
  expect(ideas[3].spec.prompt).toContain('estimated versus recorded');
  expect(ideas[3].spec.prompt).toContain('projected reservations');
  expect(ideas[3].spec.prompt).toContain('union of overlapping intervals');
  expect(ideas[5].spec.deployment.rollback).toContain('never substitutes for a deployment receipt');
});
