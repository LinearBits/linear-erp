import { describe, expect, it, vi } from 'vitest';
import { dayShortLabel } from '@erp/kit/days';
import {
  errorText,
  mediumDay,
  paymentTermsLabel,
  percent,
  shortCalendarDay,
  shortDay,
  utcDay,
  withArticle,
} from './format';
import { collectPages } from './paged';

describe('sales formatting', () => {
  it('formats shares as whole percentages', () => {
    expect(percent(null)).toBe('—');
    expect(percent(0.426)).toBe('43%');
    expect(percent(1.5)).toBe('150%');
  });

  it('names payment terms', () => {
    expect(paymentTermsLabel('net_30')).toBe('Net 30');
    expect(paymentTermsLabel('immediate')).toBe('Due on receipt');
    expect(paymentTermsLabel('50% upfront')).toBe('50% upfront');
    expect(paymentTermsLabel(null)).toBe('');
  });

  it('reads dates and timestamps in UTC, and leaves bad input blank', () => {
    expect(shortDay('2026-03-04')).toBe(shortDay('2026-03-04T10:00:00Z'));
    expect(shortDay('2026-03-04')).toBe(dayShortLabel('2026-03-04'));
    expect(shortDay('2026-03-04')).not.toContain('2026');
    expect(shortDay('')).toBe('');
    expect(shortDay('not a date')).toBe('');
    expect(shortDay(42)).toBe('');
    expect(mediumDay('2026-03-04T23:59:00Z')).toBe(mediumDay('2026-03-04'));
    expect(mediumDay('2026-03-04')).toContain('2026');
    expect(mediumDay('2026-03-03T18:00:00-06:00')).toBe(mediumDay('2026-03-04'));
    expect(mediumDay('04/03/2026')).toBe('');
  });

  it('reads the UTC day of a date or timestamp, and only real days', () => {
    expect(utcDay('2026-03-04')).toBe('2026-03-04');
    expect(utcDay('2026-03-04T23:30:00-05:00')).toBe('2026-03-05');
    expect(utcDay('2026-02-31')).toBe('');
    expect(utcDay('42')).toBe('');
    expect(utcDay(null)).toBe('');
  });

  it('keeps the calendar day a timestamp names, whatever its offset', () => {
    expect(shortCalendarDay('2026-03-04T23:30:00-05:00')).toBe(shortDay('2026-03-04'));
    expect(shortCalendarDay('2026-03-04T00:30:00+03:00')).toBe(shortDay('2026-03-04'));
    expect(shortCalendarDay('2026-03-04T00:30:00')).toBe(shortDay('2026-03-04'));
    expect(shortCalendarDay('')).toBe('');
    expect(shortCalendarDay('soon')).toBe('');
    expect(shortCalendarDay(null)).toBe('');
  });

  it('puts the right article before a noun', () => {
    expect(withArticle('invoice')).toBe('an invoice');
    expect(withArticle('Order')).toBe('an Order');
    expect(withArticle('price list')).toBe('a price list');
    expect(withArticle('overdue invoice', true)).toBe('An overdue invoice');
    expect(withArticle('paid invoice', true)).toBe('A paid invoice');
  });

  it('takes the message of an error, or the fallback', () => {
    expect(errorText(new Error('Nope'), 'Failed')).toBe('Nope');
    expect(errorText(new Error(''), 'Failed')).toBe('Failed');
    expect(errorText('string', 'Failed')).toBe('Failed');
  });
});

describe('collectPages', () => {
  it('stops at a short page', async () => {
    const fetchPage = vi.fn(async (page: number) =>
      page === 1 ? { items: [1, 2], total: 9 } : { items: [3], total: 9 },
    );
    await expect(collectPages(fetchPage, 2, 5)).resolves.toEqual({
      rows: [1, 2, 3],
      total: 9,
      capped: true,
    });
    expect(fetchPage).toHaveBeenCalledTimes(2);
  });

  it('stops once every row is read', async () => {
    const fetchPage = vi.fn(async () => ({ items: [1, 2], total: 2 }));
    await expect(collectPages(fetchPage, 2, 5)).resolves.toEqual({
      rows: [1, 2],
      total: 2,
      capped: false,
    });
    expect(fetchPage).toHaveBeenCalledTimes(1);
  });

  it('stops at the page cap and reports the rest', async () => {
    const fetchPage = vi.fn(async (page: number) => ({ items: [page, page], total: 100 }));
    const result = await collectPages(fetchPage, 2, 3);
    expect(result.rows).toEqual([1, 1, 2, 2, 3, 3]);
    expect(result.capped).toBe(true);
    expect(fetchPage).toHaveBeenCalledTimes(3);
  });
});
