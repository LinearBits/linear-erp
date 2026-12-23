import { describe, expect, it } from 'vitest';
import { formatDateTime, formatTime } from '@erp/kit/format';
import {
  dndActive,
  dndUntilLabel,
  isRowOn,
  NOTIFICATION_CATEGORIES,
  readPrefs,
  withDnd,
  withRows,
} from './notificationPrefs';

const rows = NOTIFICATION_CATEGORIES.flatMap((c) => c.rows);
const row = (id: string) => rows.find((r) => r.id === id)!;

describe('notification preferences', () => {
  it('reads the stored object defensively', () => {
    expect(readPrefs(null)).toEqual({});
    expect(readPrefs('{"inApp":{"mention":false}}')).toEqual({ inApp: { mention: false } });
    expect(readPrefs('not json')).toEqual({});
    expect(readPrefs([1])).toEqual({});
  });

  it('applies the server defaults to unset switches', () => {
    expect(isRowOn({}, 'inApp', row('mention'))).toBe(true);
    expect(isRowOn({}, 'email', row('mention'))).toBe(false);
    expect(isRowOn({}, 'email', row('payslip'))).toBe(true);
    expect(isRowOn({ email: { payslip: false } }, 'email', row('payslip'))).toBe(false);
  });

  it('has a switch for each kind of notice the ERP sends by itself', () => {
    const kinds = ['ticket_assigned', 'late_ticket', 'overdue', 'task_overdue', 'low_stock'];
    for (const kind of kinds) {
      const owner = rows.filter((r) => r.typeIds.includes(kind));
      expect(owner.map((r) => r.id)).toEqual([kind]);
      expect(isRowOn({}, 'inApp', owner[0]!)).toBe(true);
      expect(isRowOn({}, 'email', owner[0]!)).toBe(false);
    }
  });

  it('sets every type a switch covers, keeping other keys', () => {
    const next = withRows(
      { inApp: { approval: true }, dnd: { enabled: false } },
      'inApp',
      [row('workflow')],
      false,
    );
    expect(next).toEqual({
      inApp: { approval: true, workflow: false, alert: false, info: false, system: false },
      dnd: { enabled: false },
    });
  });

  it('holds emails back for eight hours', () => {
    const now = Date.parse('2026-11-28T10:00:00Z');
    const on = withDnd({ email: { mention: true } }, true, now);
    expect(on.dnd).toEqual({ enabled: true, until: '2026-11-28T18:00:00.000Z' });
    expect(on['email']).toEqual({ mention: true });
    expect(dndActive(on.dnd, now + 3_600_000)).toBe(true);
    expect(dndActive(on.dnd, now + 9 * 3_600_000)).toBe(false);
    expect(dndActive(withDnd(on, false, now).dnd, now)).toBe(false);
    expect(dndActive({ enabled: true }, now)).toBe(true);
  });

  it('names when Do not disturb ends: the time today, the date and time beyond', () => {
    const now = new Date(2026, 11, 2, 10, 0);
    const later = new Date(2026, 11, 2, 18, 0);
    const tomorrow = new Date(2026, 11, 3, 2, 0);
    expect(dndUntilLabel(later.toISOString(), now)).toBe(formatTime(later));
    expect(dndUntilLabel(tomorrow.toISOString(), now)).toBe(formatDateTime(tomorrow));
    expect(dndUntilLabel('not a date', now)).toBe('');
  });
});
