import { describe, expect, it } from 'vitest';
import {
  addressesIn,
  draftFrom,
  draftProblem,
  newDraft,
  onItsWay,
  reportLabel,
  runOutcome,
  saveBody,
  whenLabel,
  withReport,
  zoneOptions,
  type Delivery,
  type ReportChoice,
  type Schedule,
  type ScheduleRun,
} from './schedules';

const reports: readonly ReportChoice[] = [
  { id: 'sales', title: 'Sales', days: 'span' },
  { id: 'balance_sheet', title: 'Balance sheet', days: 'as_of' },
  { id: 'low_stock', title: 'Low stock', days: 'now' },
];
const page = { schedules: [], reports, time_zone: 'Africa/Cairo', email_ready: true };
const schedule: Schedule = {
  id: 'a',
  name: 'Mondays',
  report: 'sales',
  period: 'last_7_days',
  frequency: 'weekly',
  weekday: 1,
  time: '08:30',
  time_zone: 'Africa/Cairo',
  recipients: ['a@example.com', 'b@example.com'],
  active: true,
};
const run = (statuses: readonly Delivery['status'][], extra: Partial<ScheduleRun> = {}) => ({
  id: 'r',
  due_at: '2026-12-22T05:00:00Z',
  created_at: '2026-12-22T05:00:01Z',
  failed: false,
  asked: false,
  deliveries: statuses.map((status, i) => ({
    to: `p${i}@example.com`,
    status,
    send_at: '2026-12-22T05:00:01Z',
    ...(status === 'failed' ? { error: 'No such mailbox' } : {}),
  })),
  ...extra,
});

describe('a schedule in words', () => {
  it('says when it goes', () => {
    expect(whenLabel(schedule)).toBe('Every Monday at 08:30');
    expect(whenLabel({ frequency: 'daily', time: '07:00' })).toBe('Every day at 07:00');
    expect(whenLabel({ frequency: 'monthly', month_day: 5, time: '07:00' })).toBe(
      'On day 5 of each month at 07:00',
    );
    expect(whenLabel({ frequency: 'monthly', month_day: 31, time: '07:00' })).toBe(
      'On the last day of each month at 07:00',
    );
  });

  it('names the report and its days', () => {
    expect(reportLabel(schedule, reports)).toBe('Sales: the last 7 full days');
    expect(reportLabel({ ...schedule, report: 'low_stock' }, reports)).toBe('Low stock');
  });
});

describe('the form', () => {
  it('starts from the report it was opened on, in the company’s time zone', () => {
    expect(newDraft('n', 'balance_sheet', page)).toMatchObject({
      report: 'balance_sheet',
      period: 'yesterday',
      timeZone: 'Africa/Cairo',
    });
    expect(newDraft('n', 'payroll', page).report).toBe('sales');
  });

  it('drops days the next report cannot cover', () => {
    const draft = { ...newDraft('n', 'sales', page), period: 'last_7_days' };
    expect(withReport(draft, 'balance_sheet', reports).period).toBe('yesterday');
    expect(withReport(draft, 'low_stock', reports).period).toBe('last_7_days');
  });

  it('reads addresses however they were typed, each once', () => {
    expect(addressesIn(' a@x.com, b@x.com;\nA@x.com\n\n c@x.com ')).toEqual([
      'a@x.com',
      'b@x.com',
      'c@x.com',
    ]);
  });

  it('says what is missing', () => {
    const draft = newDraft('n', 'sales', page);
    expect(draftProblem(draft)?.error).toBe('Add at least one email address.');
    expect(draftProblem({ ...draft, recipients: 'owner' })?.error).toBe(
      '“owner” is not an email address.',
    );
    const many = Array.from({ length: 11 }, (_, i) => `p${i}@x.com`).join('\n');
    expect(draftProblem({ ...draft, recipients: many })?.error).toMatch(/at most 10/);
    expect(draftProblem({ ...draft, recipients: 'a@x.com', time: '' })?.field).toBe('time');
    expect(draftProblem({ ...draft, recipients: 'a@x.com' })).toBeNull();
  });

  it('sends only the day its cadence uses', () => {
    expect(saveBody(draftFrom(schedule))).toEqual({
      new: false,
      id: 'a',
      name: 'Mondays',
      report: 'sales',
      period: 'last_7_days',
      frequency: 'weekly',
      weekday: 1,
      time: '08:30',
      time_zone: 'Africa/Cairo',
      recipients: ['a@example.com', 'b@example.com'],
      active: true,
    });
    expect(saveBody({ ...draftFrom(schedule), frequency: 'daily' })).not.toHaveProperty('weekday');
  });

  it('offers the company’s own zone first, once', () => {
    const zones = zoneOptions('Africa/Cairo').map((o) => o.value);
    expect(zones[0]).toBe('Africa/Cairo');
    expect(zones.filter((z) => z === 'Africa/Cairo')).toHaveLength(1);
  });
});

describe('how a run went', () => {
  it('tells sent, on its way, bounced and refused apart', () => {
    expect(runOutcome(run(['sent', 'sent'])).label).toBe('Sent to 2 addresses');
    expect(runOutcome(run(['sent', 'queued'])).label).toBe('Sending');
    expect(runOutcome(run(['sent', 'failed']))).toEqual({
      tone: 'bad',
      label: '1 of 2 not delivered',
      reason: 'No such mailbox',
    });
    expect(runOutcome(run([], { failed: true, error: 'No longer allowed' }))).toEqual({
      tone: 'bad',
      label: 'Not sent',
      reason: 'No longer allowed',
    });
    expect(runOutcome(run(['cancelled'])).label).toBe('Stopped before it left');
    expect(runOutcome(run([])).label).toBe('Delivery details are no longer kept');
  });

  it('is read again only while an email is fresh in the queue', () => {
    const at = Date.parse('2026-12-22T05:00:30Z');
    expect(onItsWay(run(['queued']), at)).toBe(true);
    expect(onItsWay(run(['queued']), at + 10 * 60_000)).toBe(false);
    expect(onItsWay(run(['sent']), at)).toBe(false);
    expect(onItsWay(null, at)).toBe(false);
  });
});
