import { describe, expect, it } from 'vitest';
import { formatDateTime } from '@erp/kit/format';
import { errorText, eventsByStart, eventStatusLabel } from './boxOffice';

describe('box office helpers', () => {
  it('orders events soonest first, undated last', () => {
    const ids = eventsByStart([
      { id: 'none' },
      { id: 'late', starts_at: '2026-12-20T18:00:00Z' },
      { id: 'soon', starts_at: '2026-12-02T18:00:00Z' },
      { id: 'bad', starts_at: 'not a date' },
    ]).map((e) => e.id);
    expect(ids.slice(0, 2)).toEqual(['soon', 'late']);
    expect(ids.slice(2).sort()).toEqual(['bad', 'none']);
  });

  it('labels statuses and dates', () => {
    expect(eventStatusLabel('published')).toBe('On sale');
    expect(eventStatusLabel('mystery')).toBe('mystery');
    expect(eventStatusLabel(undefined)).toBe('');
    expect(formatDateTime('nope')).toBe('');
    expect(formatDateTime('2026-12-02T18:00:00Z')).not.toBe('');
  });

  it('says what went wrong', () => {
    expect(errorText(new Error('Sold out'), 'fallback')).toBe('Sold out');
    expect(errorText('boom', 'fallback')).toBe('fallback');
  });
});
