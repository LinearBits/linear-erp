import { describe, expect, it } from 'vitest';
import { sortRowsBy } from '@erp/kit/sort';
import {
  canMoveReview,
  DEFAULT_REVIEW_SORT,
  errorText,
  goalHealth,
  goalsToWatch,
  REVIEW_SORTS,
  reviewMove,
  reviewPeriods,
  reviewSortReaders,
  reviewsInYear,
  reviewYears,
  scoreDistribution,
  scoreOutOf5,
  summarizeGoals,
  timeElapsed,
  toGoal,
  toReview,
  type Goal,
  type Review,
} from './performanceHub';

const TODAY = '2026-11-28';

function goal(id: string, extra: Partial<Goal> = {}): Goal {
  return {
    id,
    employeeId: 'e1',
    name: id,
    metric: '',
    target: null,
    due: null,
    created: '2026-01-01',
    status: 'active',
    ...extra,
  };
}

function review(id: string, extra: Partial<Review> = {}): Review {
  return {
    id,
    employeeId: 'e1',
    reviewerId: 'e2',
    name: '',
    start: '2026-01-01',
    end: '2026-06-30',
    score: null,
    stage: 'draft',
    updatedAt: '',
    ...extra,
  };
}

describe('performance hub', () => {
  it('reads goals and reviews from records, defaulting unknown statuses', () => {
    expect(
      toGoal({ id: 'g', name: ' Sell ', target_value: '12', due_date: '2026-12-01T00:00:00Z' }),
    ).toMatchObject({ name: 'Sell', target: 12, due: '2026-12-01', status: 'draft' });
    expect(toGoal({ name: 'no id' })).toBeNull();
    expect(
      toReview({
        id: 'r',
        status: 'submitted',
        overall_score: 4.5,
        review_period_end: '2026-06-30',
      }),
    ).toMatchObject({ stage: 'submitted', score: 4.5, end: '2026-06-30' });
    expect(toReview({ id: 'r', status: 'weird', overall_score: null })).toMatchObject({
      stage: 'draft',
      score: null,
    });
  });

  it('measures time elapsed and health of an active goal', () => {
    const g = goal('g', { created: '2026-11-01', due: '2026-12-01' });
    expect(timeElapsed(g, '2026-11-16')).toBeCloseTo(0.5, 2);
    expect(timeElapsed(g, '2026-12-20')).toBe(1);
    expect(timeElapsed(goal('x'), TODAY)).toBeNull();
    expect(goalHealth(g, '2026-11-10')).toBe('on_track');
    expect(goalHealth(g, '2026-11-28')).toBe('closing');
    expect(goalHealth(g, '2026-12-02')).toBe('overdue');
    expect(goalHealth(goal('x'), TODAY)).toBe('no_due');
  });

  it('summarizes goals: status mix, overdue, due soon, completion of live goals', () => {
    const summary = summarizeGoals(
      [
        goal('a', { due: '2026-11-01' }),
        goal('b', { due: '2026-12-10' }),
        goal('c', { due: '2027-06-01' }),
        goal('d', { status: 'completed' }),
        goal('e', { status: 'cancelled', due: '2026-01-01' }),
        goal('f', { status: 'draft' }),
      ],
      TODAY,
    );
    expect(summary.byStatus).toEqual({ draft: 1, active: 3, completed: 1, cancelled: 1 });
    expect(summary.overdue).toBe(1);
    expect(summary.dueSoon).toBe(1);
    expect(summary.completionRate).toBeCloseTo(0.25);
    expect(summarizeGoals([], TODAY).completionRate).toBeNull();
  });

  it('lists active goals to watch, overdue first', () => {
    const list = goalsToWatch(
      [
        goal('later', { due: '2027-06-01' }),
        goal('late', { due: '2026-11-01' }),
        goal('undated'),
        goal('done', { status: 'completed', due: '2026-01-01' }),
      ],
      TODAY,
    );
    expect(list.map((w) => w.goal.id)).toEqual(['late', 'later', 'undated']);
    expect(list[0]!.health).toBe('overdue');
  });

  it('moves reviews only through their functions', () => {
    expect(reviewMove('draft', 'submitted')).toEqual({
      fn: 'submitPerformanceReview',
      needsReason: false,
    });
    expect(reviewMove('submitted', 'approved')?.fn).toBe('approvePerformanceReview');
    expect(reviewMove('submitted', 'draft')).toEqual({
      fn: 'rejectPerformanceReview',
      needsReason: true,
    });
    expect(reviewMove('approved', 'acknowledged')).toBeNull();
    expect(reviewMove('draft', 'approved')).toBeNull();
  });

  it('offers a board move only to whom the server lets make it', () => {
    const review = { employeeId: 'e1', reviewerId: 'r1', score: 4 };
    const editor = { edit: true, approve: false };
    const approver = { edit: true, approve: true };
    // The reviewer submits their draft; an editor who is not the reviewer cannot.
    expect(canMoveReview(review, 'draft', 'submitted', 'r1', editor)).toBe(true);
    expect(canMoveReview({ ...review, score: null }, 'draft', 'submitted', 'r1', editor)).toBe(
      false,
    );
    expect(canMoveReview(review, 'draft', 'submitted', 'x1', editor)).toBe(false);
    expect(canMoveReview(review, 'draft', 'submitted', '', editor)).toBe(false);
    expect(canMoveReview(review, 'draft', 'submitted', 'x1', approver)).toBe(true);
    // The reviewer cannot approve their own review, though they may send it back.
    expect(canMoveReview(review, 'submitted', 'approved', 'r1', approver)).toBe(false);
    expect(canMoveReview(review, 'submitted', 'draft', 'r1', approver)).toBe(true);
    expect(canMoveReview(review, 'submitted', 'approved', 'x1', approver)).toBe(true);
    // Nobody moves a review of themselves, and acknowledging stays the reviewee's.
    expect(canMoveReview(review, 'submitted', 'approved', 'e1', approver)).toBe(false);
    expect(canMoveReview(review, 'approved', 'acknowledged', 'x1', approver)).toBe(false);
  });

  it('filters reviews by the year their period ends and lists the years', () => {
    const reviews = [
      review('a', { end: '2025-12-31' }),
      review('b', { end: '2026-06-30' }),
      review('c', { end: null, start: '2026-01-01' }),
    ];
    expect(reviewYears(reviews)).toEqual([2026, 2025]);
    expect(reviewsInYear(reviews, 2026).map((r) => r.id)).toEqual(['b', 'c']);
    expect(reviewsInYear(reviews, null)).toHaveLength(3);
  });

  it('buckets scores 1–5 and averages them', () => {
    const s = scoreDistribution([
      review('a', { score: 4.6 }),
      review('b', { score: 4 }),
      review('c', { score: 1.2 }),
      review('d'),
    ]);
    expect(s.buckets).toEqual([1, 0, 0, 1, 1]);
    expect(s.scored).toBe(3);
    expect(s.average).toBeCloseTo(3.267, 2);
    expect(scoreDistribution([]).average).toBeNull();
  });

  it('reads a failure message, falling back when there is none', () => {
    expect(errorText(new Error('Review is locked'), 'Failed')).toBe('Review is locked');
    expect(errorText(new Error(''), 'Failed')).toBe('Failed');
    expect(errorText('nope', 'Failed')).toBe('Failed');
  });

  it('lists every active goal when the limit is lifted', () => {
    const goals = Array.from({ length: 10 }, (_, i) => goal(`g${i}`));
    expect(goalsToWatch(goals, TODAY)).toHaveLength(8);
    expect(goalsToWatch(goals, TODAY, Infinity)).toHaveLength(10);
  });

  it('offers every review, then each year with its count', () => {
    const reviews = [
      review('a', { end: '2026-06-30' }),
      review('b', { end: '2026-12-31' }),
      review('c', { end: '2025-12-31' }),
    ];
    expect(reviewPeriods(reviews, [2026, 2025])).toEqual([
      { value: 'all', label: 'All', count: 3 },
      { value: '2026', label: '2026', count: 2 },
      { value: '2025', label: '2025', count: 1 },
    ]);
    expect(reviewPeriods([], [])).toEqual([{ value: 'all', label: 'All', count: 0 }]);
  });

  it('writes a score on the five-point scale', () => {
    expect(scoreOutOf5(4)).toBe('4 of 5');
    expect(scoreOutOf5(3.5)).toBe('3.5 of 5');
  });

  it('sorts reviews by a list column, blanks last, keeping the read order on ties', () => {
    const names = new Map([
      ['e1', 'Cleo'],
      ['e2', 'Ana'],
      ['e3', 'Bo'],
    ]);
    const nameOf = (id: string) => names.get(id) ?? '';
    const stageOf = (r: Review) => r.stage;
    const list = [
      review('a', { employeeId: 'e1', end: '2026-06-30', score: 4, stage: 'approved' }),
      review('b', {
        employeeId: 'e2',
        end: '2026-12-31',
        score: null,
        stage: 'draft',
        updatedAt: '2026-11-20T10:00:00Z',
      }),
      review('c', {
        employeeId: 'e3',
        end: '2025-12-31',
        score: 2,
        stage: 'submitted',
        updatedAt: '2026-11-27T10:00:00Z',
      }),
    ];
    const readers = reviewSortReaders(nameOf, stageOf);
    const ids = (sort: string) => sortRowsBy(list, sort, readers).map((r) => r.id);
    expect(REVIEW_SORTS).toContain(DEFAULT_REVIEW_SORT);
    expect(ids(DEFAULT_REVIEW_SORT)).toEqual(['b', 'a', 'c']);
    expect(ids('employee')).toEqual(['b', 'c', 'a']);
    expect(ids('score')).toEqual(['c', 'a', 'b']);
    expect(ids('-score')).toEqual(['a', 'c', 'b']);
    expect(ids('stage')).toEqual(['b', 'c', 'a']);
    expect(ids('-updated')).toEqual(['c', 'b', 'a']);
    expect(ids('nonsense')).toEqual(['a', 'b', 'c']);
  });
});
