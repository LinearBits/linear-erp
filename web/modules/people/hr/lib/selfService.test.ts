import { describe, expect, it } from 'vitest';
import { numOrNull } from './raw';
import {
  averageScore,
  canWithdraw,
  readMyClock,
  readMyLeave,
  readMyProfile,
  readMyReviews,
  readMyShifts,
  readMyTraining,
  tenureLabel,
  toBalanceRow,
  trainingAlerts,
} from './selfService';

describe('readMyProfile', () => {
  it('is null for a member with no employee record', () => {
    expect(readMyProfile({ employee: null })).toBeNull();
    expect(readMyProfile(null)).toBeNull();
  });
  it('reads the profile', () => {
    expect(
      readMyProfile({ employee: { id: 'e1', full_name: 'Amira', job_title: 'Chef' } }),
    ).toMatchObject({ id: 'e1', name: 'Amira', jobTitle: 'Chef', phone: '' });
  });
});

describe('readMyClock', () => {
  it('reads getMyAttendance', () => {
    expect(
      readMyClock({
        attendance: { work_date: '2026-11-28T00:00:00Z', clock_in: '2026-11-28T08:00:00Z' },
        clocked_in: true,
      }),
    ).toEqual({
      clockedIn: true,
      day: '2026-11-28',
      clockIn: '2026-11-28T08:00:00Z',
      clockOut: null,
      status: '',
      notOnTimesheet: false,
    });
    expect(readMyClock({ attendance: null, clocked_in: false }).clockedIn).toBe(false);
  });
  it('reads a bare clockAttendance answer', () => {
    const clock = readMyClock({
      work_date: '2026-11-28',
      clock_in: '2026-11-28T08:00:00Z',
      clock_out: '2026-11-28T16:00:00Z',
      status: 'present',
    });
    expect(clock.clockedIn).toBe(false);
    expect(clock.status).toBe('present');
  });
});

describe('readMyLeave', () => {
  it('names balances and requests by their leave type', () => {
    const leave = readMyLeave({
      year: 2026,
      leave_types: [
        { id: 't1', name: 'Annual', is_paid: true },
        { id: 't2', name: 'Sick', is_paid: true },
      ],
      balances: [
        { leave_type_id: 't2', balance: 5, available: 5, used_days: 1 },
        { leave_type_id: 't1', balance: 20, available: 18, used_days: 3 },
      ],
      requests: [
        {
          id: 'r1',
          leave_type_id: 't1',
          start_date: '2026-12-01T00:00:00Z',
          end_date: '2026-12-02T00:00:00Z',
          days: 2,
          status: 'pending',
        },
        { id: 'bad' },
      ],
    });
    expect(leave.balances.map((b) => b.typeName)).toEqual(['Annual', 'Sick']);
    expect(leave.balances[0]).toMatchObject({ balance: 20, available: 18, used: 3, paid: true });
    expect(leave.requests).toHaveLength(1);
    expect(leave.requests[0]).toMatchObject({ typeName: 'Annual', start: '2026-12-01', days: 2 });
    expect(leave.leaveTypes).toEqual([
      { id: 't1', name: 'Annual', paid: true },
      { id: 't2', name: 'Sick', paid: true },
    ]);
  });
  it('knows what can still be withdrawn', () => {
    expect(canWithdraw({ status: 'pending', start: '2026-01-01' }, '2026-11-28')).toBe(true);
    expect(canWithdraw({ status: 'approved', start: '2026-12-01' }, '2026-11-28')).toBe(true);
    expect(canWithdraw({ status: 'approved', start: '2026-11-28' }, '2026-11-28')).toBe(false);
    expect(canWithdraw({ status: 'rejected', start: '2026-12-01' }, '2026-11-28')).toBe(false);
  });
});

describe('shifts, reviews, training', () => {
  it('sorts shifts by start', () => {
    const shifts = readMyShifts([
      { id: 'b', shift_start: '2026-12-02T08:00:00Z', shift_end: '2026-12-02T16:00:00Z' },
      { id: 'a', shift_start: '2026-12-01T08:00:00Z', shift_end: '2026-12-01T12:00:00Z' },
      { id: '', shift_start: 'x' },
    ]);
    expect(shifts.map((s) => s.id)).toEqual(['a', 'b']);
  });
  it('reads reviews with optional scores', () => {
    const reviews = readMyReviews({
      reviews: [
        { id: 'r1', status: 'approved', overall_score: 4, review_period_end: '2026-06-30' },
        { id: 'r2', status: 'acknowledged', overall_score: null },
      ],
    });
    expect(reviews.map((r) => r.score)).toEqual([4, null]);
    expect(averageScore(reviews.map((r) => r.score))).toBe(4);
    expect(averageScore([3, 4, 4])).toBe(3.7);
    expect(averageScore([null])).toBeNull();
  });
  it('reads training and its alerts', () => {
    const training = readMyTraining({
      today: '2026-11-28',
      enrollments: [
        { id: 'a', course_name: 'Fire safety', status: 'assigned', due_date: '2026-11-01' },
        { id: 'b', status: 'completed', expires_at: '2026-12-10' },
        { id: 'c', status: 'completed', expires_at: '2027-06-10' },
        { id: 'd', status: 'assigned', archived: true, due_date: '2026-01-01' },
      ],
    });
    expect(training.enrollments).toHaveLength(3);
    expect(training.enrollments[1]!.course).toBe('Course');
    expect(trainingAlerts(training.enrollments, training.today)).toEqual({
      overdue: 1,
      expiring: 1,
    });
  });
  it('does not warn about a course that was completed again', () => {
    const done = { course_name: 'Fire safety', course_code: 'FIRE', status: 'completed' };
    const training = readMyTraining({
      today: '2026-11-28',
      enrollments: [
        { ...done, id: 'new', completed_at: '2026-11-20', expires_at: '2027-11-20' },
        { ...done, id: 'old', completed_at: '2025-12-05', expires_at: '2026-12-05' },
      ],
    });
    expect(trainingAlerts(training.enrollments, training.today).expiring).toBe(0);
  });
});

describe('profile figures', () => {
  it('words tenure', () => {
    expect(tenureLabel('2023-09-15', '2026-11-28')).toBe('3 yr 2 mo');
    expect(tenureLabel('2026-06-28', '2026-11-28')).toBe('5 mo');
    expect(tenureLabel('2025-11-28', '2026-11-28')).toBe('1 yr');
    expect(tenureLabel('2026-11-20', '2026-11-28')).toBe('Under a month');
    expect(tenureLabel('2026-12-01', '2026-11-28')).toBeNull();
  });
  it('reads a balance with its used share', () => {
    expect(
      toBalanceRow({ id: 'b', leave_type_id: 't', year: 2026, balance: 15, used_days: 5 }),
    ).toEqual({ id: 'b', typeId: 't', year: 2026, left: 15, used: 5, share: 0.25 });
  });
});

describe('numOrNull', () => {
  it('returns null for non-numeric or blank values and preserves zero', () => {
    expect(numOrNull('not-a-number')).toBeNull();
    expect(numOrNull(NaN)).toBeNull();
    expect(numOrNull('   ')).toBeNull();
    expect(numOrNull(null)).toBeNull();
    expect(numOrNull('0')).toBe(0);
    expect(numOrNull(4.5)).toBe(4.5);
  });
});
