import { describe, expect, it } from 'vitest';
import {
  candidateNote,
  candidateState,
  checkTotals,
  hoursText,
  ruleLabel,
  rulesPayload,
  shiftToCover,
  type CoverCandidate,
  type RosterCheck,
  type Violation,
} from './roster';

const violation = (patch: Partial<Violation>): Violation => ({
  rule: 'rest',
  employee_id: 'e1',
  shift_ids: ['late', 'early'],
  day: '2026-06-03',
  measured: 7,
  limit: 11,
  message: '7 hours of rest before the shift on 2026-06-03; 11 are required',
  ...patch,
});

const candidate = (patch: Partial<CoverCandidate>): CoverCandidate => ({
  employee_id: 'e2',
  name: 'Basil Nour',
  job_title: 'Cashier',
  eligible: true,
  busy: false,
  on_leave: false,
  breaches: [],
  week_hours_before: 8,
  week_hours_after: 16,
  rest_before_hours: 16,
  rest_after_hours: null,
  same_role_shifts: 2,
  ...patch,
});

describe('rules', () => {
  it('sends only the limits a planner tries in place of the roster rule', () => {
    expect(rulesPayload('rule', 'rule')).toEqual({});
    expect(rulesPayload('8', 'rule')).toEqual({ min_rest_hours: 8 });
    expect(rulesPayload('12', '40')).toEqual({ min_rest_hours: 12, max_weekly_hours: 40 });
  });

  it('names the rules and falls back to the stored id', () => {
    expect(ruleLabel('rest')).toBe('Rest between days');
    expect(ruleLabel('leave')).toBe('On approved leave');
    expect(ruleLabel('a_future_rule')).toBe('a_future_rule');
  });
});

describe('check totals', () => {
  const check: RosterCheck = {
    schedule: { id: 's1' },
    rules: {
      min_rest_hours: 11,
      max_daily_hours: 12,
      max_weekly_hours: 48,
      max_consecutive_days: 6,
    },
    violations: [
      violation({}),
      violation({ rule: 'daily_hours', employee_id: 'e1' }),
      violation({ rule: 'leave', employee_id: 'e2' }),
      violation({ rule: 'rest', employee_id: 'e3' }),
    ],
    employees: [
      { employee_id: 'e1', name: 'A', shifts: 3, hours: 24, breaches: 2 },
      { employee_id: 'e2', name: 'B', shifts: 1, hours: 8, breaches: 1 },
      { employee_id: 'e3', name: 'C', shifts: 1, hours: 8, breaches: 1 },
      { employee_id: 'e4', name: 'D', shifts: 1, hours: 8, breaches: 0 },
    ],
    shifts: 6,
    hours: 48,
    leave_checked: true,
  };

  it('counts breaches, the people they touch, and each rule with leave first', () => {
    expect(checkTotals(check)).toEqual({
      breaches: 4,
      affected: 3,
      people: 4,
      byRule: [
        { rule: 'leave', count: 1 },
        { rule: 'rest', count: 2 },
        { rule: 'daily_hours', count: 1 },
      ],
    });
    expect(checkTotals(null)).toEqual({ breaches: 0, affected: 0, people: 0, byRule: [] });
  });

  it('offers the last shift of a breach for cover', () => {
    expect(shiftToCover(violation({ cover_shift_id: 'early' }))).toBe('early');
    // The breach ends on a neighbouring schedule's shift: this schedule's own is offered.
    expect(
      shiftToCover(
        violation({ shift_ids: ['own-late', 'next-early'], cover_shift_id: 'own-late' }),
      ),
    ).toBe('own-late');
    expect(shiftToCover(violation({}))).toBeNull();
  });
});

describe('cover candidates', () => {
  it('reads free, breaching, busy and on leave in that order of precedence', () => {
    expect(candidateState(candidate({}))).toBe('free');
    expect(candidateState(candidate({ eligible: false, breaches: [violation({})] }))).toBe(
      'breach',
    );
    expect(candidateState(candidate({ eligible: false, busy: true }))).toBe('busy');
    expect(candidateState(candidate({ eligible: false, on_leave: true }))).toBe('leave');
    expect(candidateState(candidate({ eligible: false, busy: true, on_leave: true }))).toBe('busy');
  });

  it('says what the shift does to a free candidate’s week, and why the others cannot', () => {
    expect(candidateNote(candidate({}))).toBe('8 h this week, 16 h with it · 16 h of rest before');
    expect(candidateNote(candidate({ rest_after_hours: 12 }))).toContain('12 h of rest after');
    expect(candidateNote(candidate({ rest_before_hours: null, week_hours_before: 7.5 }))).toBe(
      '7.5 h this week, 16 h with it',
    );
    expect(candidateNote(candidate({ eligible: false, busy: true }))).toMatch(/overlapping/);
    expect(candidateNote(candidate({ eligible: false, on_leave: true }))).toMatch(/approved leave/);
    expect(
      candidateNote(
        candidate({
          eligible: false,
          breaches: [violation({}), violation({ message: '52 hours in the week' })],
        }),
      ),
    ).toBe('7 hours of rest before the shift on 2026-06-03; 11 are required; 52 hours in the week');
  });

  it('formats hours without a trailing zero', () => {
    expect(hoursText(8)).toBe('8 h');
    expect(hoursText(7.5)).toBe('7.5 h');
    expect(hoursText(7.96)).toBe('8 h');
  });
});
