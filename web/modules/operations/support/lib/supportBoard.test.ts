import { describe, expect, it } from 'vitest';
import {
  ageLabel,
  backendOn,
  resolveTimeLabel,
  SUPPORT_KINDS,
  supportKindsFor,
  supportMove,
  supportRecordPath,
  supportStats,
  supportStepPayload,
} from './supportBoard';

const now = Date.parse('2026-11-28T12:00:00Z');
const hoursAgo = (h: number) => new Date(now - h * 3_600_000).toISOString();

describe('support desk board', () => {
  it('moves only along the lifecycle', () => {
    expect(supportMove('open', 'pending')).toEqual({ step: 'escalate', reason: null });
    expect(supportMove('open', 'resolved')).toEqual({ step: 'resolve', reason: 'required' });
    expect(supportMove('pending', 'resolved')?.step).toBe('resolve');
    expect(supportMove('resolved', 'closed')).toEqual({ step: 'close', reason: 'optional' });
    expect(supportMove('pending', 'open')).toBeNull();
    expect(supportMove('closed', 'open')).toBeNull();
    expect(supportMove('resolved', 'pending')).toBeNull();
  });

  it('sends the note as the resolution', () => {
    expect(supportStepPayload({ id: 't1' }, '  Replaced the till  ')).toEqual({
      id: 't1',
      resolution: 'Replaced the till',
    });
    expect(supportStepPayload({ id: 't1' }, ' ')).toEqual({ id: 't1' });
  });

  it('ages records from when they opened', () => {
    expect(ageLabel({ opened_at: hoursAgo(0.5) }, now)).toBe('now');
    expect(ageLabel({ created_at: hoursAgo(5) }, now)).toBe('5 h');
    expect(ageLabel({ opened_at: hoursAgo(72) }, now)).toBe('3 d');
    expect(ageLabel({}, now)).toBe('');
  });

  it('counts the desk', () => {
    const stats = supportStats(
      [
        { status: 'open', priority: 'urgent', opened_at: hoursAgo(60) },
        { status: 'open', priority: 'low', opened_at: hoursAgo(1) },
        { status: 'pending', priority: 'high', opened_at: hoursAgo(10) },
        { status: 'resolved', opened_at: hoursAgo(10), resolved_at: hoursAgo(6) },
        { status: 'closed', opened_at: hoursAgo(30), resolved_at: hoursAgo(20) },
      ],
      now,
    );
    expect(stats).toEqual({
      open: 2,
      escalated: 1,
      urgent: 2,
      stale: 1,
      resolved: 1,
      closed: 1,
      // The urgent ticket opened 60 hours ago counts once, as stale.
      load: { normal: 1, urgent: 1, stale: 1 },
      medianResolveHours: 7,
    });
  });

  it('splits the desk load so each open item counts once', () => {
    const { load, open, escalated } = supportStats(
      [
        { status: 'open', priority: 'high', opened_at: hoursAgo(72) },
        { status: 'open', priority: 'urgent', opened_at: hoursAgo(80) },
        { status: 'open', priority: 'high', opened_at: hoursAgo(90) },
      ],
      now,
    );
    expect(load).toEqual({ normal: 0, urgent: 0, stale: 3 });
    expect(load.normal + load.urgent + load.stale).toBe(open + escalated);
  });
});

describe('resolveTimeLabel', () => {
  it('reads in minutes under an hour and in hours from there', () => {
    expect(resolveTimeLabel(null)).toBe('—');
    expect(resolveTimeLabel(20 / 60)).toBe('20 min');
    expect(resolveTimeLabel(0)).toBe('0 min');
    expect(resolveTimeLabel(1)).toBe('1 h');
    expect(resolveTimeLabel(7)).toBe('7 h');
  });
});

describe('support desks', () => {
  const canView = (p: string) => p.endsWith(':view');

  it('lists the desks that are on and visible', () => {
    expect(
      supportKindsFor(new Set(['tickets', 'support']), canView, 'view').map((k) => k.id),
    ).toEqual(['tickets', 'cases']);
    expect(supportKindsFor(new Set(['support']), canView, 'view').map((k) => k.id)).toEqual([
      'cases',
    ]);
    expect(supportKindsFor(undefined, canView, 'create')).toEqual([]);
    expect(backendOn(new Set(), 'tickets')).toBe(true);
    expect(backendOn(new Set(['sales']), 'tickets')).toBe(false);
  });

  it('opens a ticket as its conversation and a case on its list', () => {
    const [tickets, cases] = SUPPORT_KINDS;
    expect(supportRecordPath(tickets!, 'a b')).toMatch(/\/support\/ticket\?id=a%20b$/);
    expect(supportRecordPath(cases!, 'c1')).toMatch(/\/support\/cases\?record=c1$/);
  });
});
