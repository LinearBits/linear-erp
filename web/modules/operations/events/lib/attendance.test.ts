import { describe, expect, it } from 'vitest';
import { attendance, sessionSchedule, verdictFor } from './attendance';

describe('event attendance', () => {
  it('counts sold, checked-in, and voided tickets per type and against capacity', () => {
    const a = attendance(
      [
        { ticket_type_id: 'vip', status: 'checked_in' },
        { ticket_type_id: 'vip', status: 'issued' },
        { ticket_type_id: 'std', status: 'issued' },
        { ticket_type_id: 'std', status: 'voided' },
      ],
      [
        { id: 'std', name: 'Standard', quantity_available: 97 },
        { id: 'vip', name: 'VIP', quantity_available: 8 },
      ],
      120,
    );
    expect(a).toMatchObject({ sold: 3, checkedIn: 1, voided: 1, capacity: 120, remaining: 117 });
    expect(a.checkInRate).toBeCloseTo(1 / 3);
    expect(a.byType).toEqual([
      { id: 'vip', name: 'VIP', sold: 2, checkedIn: 1, left: 8, places: 10 },
      { id: 'std', name: 'Standard', sold: 1, checkedIn: 0, left: 97, places: 98 },
    ]);
    expect(attendance([], [], null)).toMatchObject({ remaining: null, checkInRate: null });
  });

  it('lays sessions out by day with what is live and what is next', () => {
    const now = new Date(2026, 10, 28, 11, 0);
    const iso = (d: number, h: number) => new Date(2026, 10, d, h, 0).toISOString();
    const days = sessionSchedule(
      [
        { id: 'a', event_id: 'e', starts_at: iso(28, 9), ends_at: iso(28, 10) },
        { id: 'b', event_id: 'e', starts_at: iso(28, 10), ends_at: iso(28, 12) },
        { id: 'c', event_id: 'e', starts_at: iso(28, 14) },
        { id: 'd', event_id: 'e', starts_at: iso(29, 9) },
        { id: 'x', event_id: 'other', starts_at: iso(28, 9) },
        { id: 'z', event_id: 'e', starts_at: iso(28, 16), status: 'cancelled' },
      ],
      'e',
      now,
    );
    expect(
      days.map((d) => [d.day, d.sessions.map((s) => `${String(s.record.id)}:${s.state}`)]),
    ).toEqual([
      ['2026-11-28', ['a:done', 'b:live', 'c:next', 'z:cancelled']],
      ['2026-11-29', ['d:later']],
    ]);
  });

  it('admits a valid ticket for this event and refuses the rest with a reason', () => {
    expect(verdictFor({ status: 'issued', event_id: 'e' }, 'e').kind).toBe('admit');
    expect(verdictFor({ status: 'issued', event_id: 'f' }, 'e')).toMatchObject({
      reason: 'This ticket is for another event.',
    });
    expect(verdictFor({ status: 'checked_in', event_id: 'e' }, '')).toMatchObject({
      reason: 'Already checked in.',
    });
    expect(verdictFor(undefined, 'e')).toMatchObject({ reason: 'No ticket has this code.' });
  });
});
