import { describe, expect, it } from 'vitest';
import { formatDate } from '@erp/kit/format';
import { relativeTime } from './relativeTime';

const NOW = Date.UTC(2026, 8, 11, 12, 0, 0);
const ago = (ms: number) => new Date(NOW - ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe('relativeTime', () => {
  it('describes the recent past in words', () => {
    expect(relativeTime(ago(10_000), NOW)).toBe('just now');
    expect(relativeTime(ago(60_000), NOW)).toBe('a minute ago');
    expect(relativeTime(ago(5 * MIN), NOW)).toBe('5 minutes ago');
    expect(relativeTime(ago(60 * MIN), NOW)).toBe('an hour ago');
    expect(relativeTime(ago(2 * HOUR), NOW)).toBe('2 hours ago');
    expect(relativeTime(ago(23 * HOUR), NOW)).toBe('yesterday');
    expect(relativeTime(ago(3 * DAY), NOW)).toBe('3 days ago');
    expect(relativeTime(ago(8 * DAY), NOW)).toBe('last week');
    expect(relativeTime(ago(20 * DAY), NOW)).toBe('2 weeks ago');
  });

  it('falls back to a short date in the viewer locale, adding the year only when it differs', () => {
    const sameYear = new Date(NOW - 60 * DAY);
    expect(relativeTime(ago(60 * DAY), NOW)).toBe(`on ${formatDate(sameYear, { year: false })}`);
    expect(relativeTime(ago(60 * DAY), NOW)).not.toMatch(/2026/);
    const older = '2025-03-02T12:00:00.000Z';
    expect(relativeTime(older, NOW)).toBe(`on ${formatDate(older)}`);
    expect(relativeTime(older, NOW)).toMatch(/2025/);
  });

  it('treats clock skew as now and rejects garbage', () => {
    expect(relativeTime(new Date(NOW + 10 * MIN).toISOString(), NOW)).toBe('just now');
    expect(relativeTime('not a date', NOW)).toBe('');
    expect(relativeTime('', NOW)).toBe('');
  });

  it('accepts a Date for now', () => {
    expect(relativeTime(ago(2 * HOUR), new Date(NOW))).toBe('2 hours ago');
  });
});
