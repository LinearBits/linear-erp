import { describe, expect, it } from 'vitest';
import {
  addCriterion,
  defaultRubric,
  parseRubric,
  recommendationLabel,
  recommendationOf,
  removeCriterion,
  scorecardChanged,
  scorecardRevision,
  sessionsByDay,
  setComment,
  setScore,
  summarizeRubric,
} from './scorecard';

describe('parseRubric', () => {
  it('keeps valid criteria and drops the rest', () => {
    expect(
      parseRubric([
        { id: 'a', label: ' Communication ', score: 4, comment: 'Clear' },
        { id: 'a', label: 'Depth', score: '3' },
        { label: '', score: 5 },
        { label: 'Odd score', score: 9 },
        'junk',
        null,
      ]),
    ).toEqual([
      { id: 'a', label: 'Communication', score: 4, comment: 'Clear' },
      { id: 'a-1', label: 'Depth', score: 3, comment: '' },
      { id: 'c3', label: 'Odd score', score: 0, comment: '' },
    ]);
  });

  it('reads anything that is not a list as empty', () => {
    expect(parseRubric({ label: 'x' })).toEqual([]);
    expect(parseRubric(null)).toEqual([]);
  });
});

describe('editing the card', () => {
  let n = 0;
  const base = defaultRubric(() => `id${n++}`);

  it('starts with the five default criteria, unscored', () => {
    expect(base.map((c) => c.label)).toEqual([
      'Problem solving',
      'Communication',
      'Code quality',
      'Technical depth',
      'Culture add',
    ]);
    expect(summarizeRubric(base)).toEqual({ average: null, scored: 0, total: 5 });
  });

  it('scores, clears a repeated score, and averages the scored ones', () => {
    let card = setScore(base, 'id0', 4);
    card = setScore(card, 'id1', 5);
    expect(summarizeRubric(card)).toEqual({ average: 4.5, scored: 2, total: 5 });
    card = setScore(card, 'id1', 5);
    expect(card[1]?.score).toBe(0);
    expect(setScore(card, 'id2', 8)[2]?.score).toBe(0);
  });

  it('adds unique criteria and removes them', () => {
    const added = addCriterion(base, '  Ownership ', 'new');
    expect(added.at(-1)).toEqual({ id: 'new', label: 'Ownership', score: 0, comment: '' });
    expect(addCriterion(added, 'ownership', 'dup')).toHaveLength(added.length);
    expect(addCriterion(added, '   ', 'blank')).toHaveLength(added.length);
    expect(removeCriterion(added, 'new')).toHaveLength(base.length);
  });

  it('notices changes', () => {
    const saved = { rubric: base, recommendation: '' };
    expect(scorecardChanged(saved, { rubric: [...base], recommendation: '' })).toBe(false);
    expect(
      scorecardChanged(saved, { rubric: setComment(base, 'id0', 'ok'), recommendation: '' }),
    ).toBe(true);
    expect(scorecardChanged(saved, { rubric: base, recommendation: 'hire' })).toBe(true);
  });
});

describe('recommendations', () => {
  it('accepts only known values', () => {
    expect(recommendationOf('lean_hire')).toBe('lean_hire');
    expect(recommendationOf('maybe')).toBe('');
    expect(recommendationLabel('strong_hire')).toBe('Strong hire');
  });
});

describe('sessionsByDay', () => {
  it('groups by day, newest first, skipping undated rooms', () => {
    const groups = sessionsByDay([
      { id: 'a', createdAt: '2026-11-27T09:00:00Z' },
      { id: 'b', createdAt: '2026-11-28T10:00:00Z' },
      { id: 'c', createdAt: '2026-11-27T15:00:00Z' },
      { id: 'd', createdAt: '' },
    ]);
    expect(groups.map((g) => [g.day, g.sessions.map((s) => s.id)])).toEqual([
      ['2026-11-28', ['b']],
      ['2026-11-27', ['a', 'c']],
    ]);
  });
});

describe('scorecardRevision', () => {
  it('changes with the criteria or recommendation only', () => {
    const rubric = [{ id: 'a', label: 'Depth', score: 3, comment: '' }];
    const base = scorecardRevision({ rubric, recommendation: 'hire' });
    expect(scorecardRevision({ rubric: [...rubric], recommendation: 'hire' })).toBe(base);
    expect(scorecardRevision({ rubric, recommendation: 'no_hire' })).not.toBe(base);
    expect(
      scorecardRevision({ rubric: setScore(rubric, 'a', 4), recommendation: 'hire' }),
    ).not.toBe(base);
  });
});
