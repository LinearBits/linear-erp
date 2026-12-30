import { describe, expect, it } from 'vitest';
import {
  awayAlongside,
  balanceFit,
  peakAway,
  pendingSummary,
  readReviewDetails,
  startWindow,
  startWindowParam,
} from './leaveApprovals';
import type { LeaveRow } from './people';

const leave = (id: string, employeeId: string, start: string, end: string): LeaveRow => ({
  id,
  employeeId,
  typeId: 't',
  start,
  end,
  days: 1,
  status: 'approved',
});

describe('readReviewDetails', () => {
  it('reads decisions and yearly balances, dropping junk', () => {
    const map = readReviewDetails([
      { id: 'r1', decision: 'direct', years: [{ year: 2026, days: 3, available_days: 10 }] },
      { id: 'r2', decision: 'workflow', approval_id: 'ap', years: [] },
      { id: 'r3', note: 'HR decides.', years: [{ year: 2026, days: 2, available_days: null }] },
      null,
      { decision: 'direct' },
    ]);
    expect(map.size).toBe(3);
    expect(map.get('r1')).toEqual({
      id: 'r1',
      decision: 'direct',
      approvalId: '',
      note: '',
      years: [{ year: 2026, days: 3, available: 10 }],
    });
    expect(map.get('r2')?.approvalId).toBe('ap');
    expect(map.get('r3')).toMatchObject({ decision: 'none', note: 'HR decides.' });
    expect(map.get('r3')?.years[0]?.available).toBeNull();
    expect(readReviewDetails({}).size).toBe(0);
  });
});

describe('balanceFit', () => {
  it('flags a request that overdraws', () => {
    expect(balanceFit(3, 10)).toEqual({
      available: 10,
      requested: 3,
      after: 7,
      short: false,
      share: 0.3,
    });
    expect(balanceFit(5, 2)).toMatchObject({ after: -3, short: true, share: 1 });
    expect(balanceFit(0, 0).share).toBe(0);
  });
});

describe('who else is away', () => {
  const request = { ...leave('r', 'me', '2026-12-01', '2026-12-03'), status: 'pending' };
  const approved = [
    leave('a', 'x', '2026-11-28', '2026-12-01'),
    leave('b', 'y', '2026-12-02', '2026-12-02'),
    leave('c', 'z', '2026-12-02', '2026-12-05'),
    leave('d', 'me', '2026-12-01', '2026-12-01'),
    leave('e', 'w', '2026-12-04', '2026-12-09'),
  ];
  it('lists others overlapping, never the requester', () => {
    expect([...awayAlongside(request, approved)].sort()).toEqual(['x', 'y', 'z']);
  });
  it('finds the busiest day', () => {
    expect(peakAway(request, approved)).toBe(2);
  });
  it('counts distinct employees across long requests and clips days outside the request', () => {
    const long = { ...request, start: '2026-01-01', end: '2026-06-01' };
    const rows = [
      leave('a', 'x', '2026-05-05', '2026-05-10'),
      leave('b', 'x', '2026-05-06', '2026-05-09'),
      leave('c', 'y', '2026-05-06', '2026-05-07'),
      leave('d', 'z', '2025-12-03', '2026-01-01'),
      leave('e', 'm', '2025-12-03', '2025-12-31'),
    ];
    expect(peakAway(long, rows)).toBe(2);
    expect(peakAway({ ...long, end: '2026-01-01' }, rows)).toBe(1);
  });
});

describe('startWindow', () => {
  it('buckets by days until the start', () => {
    expect(startWindow('2026-11-28', '2026-11-28')).toBe('started');
    expect(startWindow('2026-12-04', '2026-11-28')).toBe('week');
    expect(startWindow('2026-12-20', '2026-11-28')).toBe('month');
    expect(startWindow('2027-02-01', '2026-11-28')).toBe('later');
  });
});

describe('startWindowParam', () => {
  it('keeps a known window and falls back to all', () => {
    expect(startWindowParam('week')).toBe('week');
    expect(startWindowParam('later')).toBe('later');
    expect(startWindowParam('soon')).toBe('all');
    expect(startWindowParam(null)).toBe('all');
  });
});

describe('pendingSummary', () => {
  const pending = (id: string, start: string): LeaveRow => ({
    ...leave(id, `e-${id}`, start, start),
    status: 'pending',
  });
  const rows = [
    pending('a', '2026-11-27'),
    pending('b', '2026-12-02'),
    pending('c', '2026-12-03'),
    pending('d', '2027-03-01'),
  ];
  it('counts start windows without review details', () => {
    expect(pendingSummary(rows, undefined, '2026-11-28')).toEqual({
      windows: { started: 1, week: 2, month: 0, later: 1 },
      short: 0,
      chained: 0,
    });
  });
  it('counts overdrawn and chained requests from their review details', () => {
    const reviews = readReviewDetails([
      { id: 'a', decision: 'workflow', years: [{ year: 2026, days: 3, available_days: 1 }] },
      { id: 'b', decision: 'direct', years: [{ year: 2026, days: 2, available_days: 5 }] },
      { id: 'c', decision: 'workflow', years: [{ year: 2026, days: 2, available_days: null }] },
    ]);
    expect(pendingSummary(rows, reviews, '2026-11-28')).toMatchObject({ short: 1, chained: 2 });
  });
});
