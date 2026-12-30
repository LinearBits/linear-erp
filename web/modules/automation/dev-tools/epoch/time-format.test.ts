import { describe, expect, it } from 'vitest';
import { formatCount } from '@erp/kit/format';
import {
  codeFor,
  formatDuration,
  formatRelative,
  formatZoneName,
  getCalendarStats,
  parseEpoch,
  toEpochText,
  toLocalInput,
} from './time-format';

const MOMENT = 1784253139000;

describe('epoch time-format helpers', () => {
  it('keeps milliseconds in local input and avoids overflow near Date limits', () => {
    expect(toLocalInput(MOMENT + 123)).toMatch(/\.123$/);
    expect(toLocalInput(8640000000000000)).toBe('');
    expect(toLocalInput(-8640000000000000)).toBe('');
  });

  it('writes and parses epochs in either unit', () => {
    expect(toEpochText(MOMENT, 'seconds')).toBe('1784253139');
    expect(toEpochText(MOMENT, 'milliseconds')).toBe('1784253139000');
    expect(parseEpoch(' 1784253139 ', 'seconds')).toBe(MOMENT);
    expect(parseEpoch('-5', 'milliseconds')).toBe(-5);
    expect(parseEpoch('12.5', 'seconds')).toBeNull();
    expect(parseEpoch('soon', 'seconds')).toBeNull();
  });

  it('spells a duration in its largest useful units', () => {
    expect(formatDuration(0, 90_061_000)).toBe(`${formatCount(1)}d 1h 1m`);
    expect(formatDuration(0, 3_725_000)).toBe('1h 2m');
    expect(formatDuration(65_000, 0)).toBe('1m 5s');
  });

  it('describes a moment relative to now', () => {
    expect(formatRelative(MOMENT + 2 * 86_400_000, MOMENT)).toBe('in 2 days');
    expect(formatRelative(MOMENT, MOMENT)).toBe('now');
  });

  it('names a zone by its UTC offset', () => {
    expect(formatZoneName(MOMENT, 'UTC')).toBe('UTC+0');
    expect(formatZoneName(Date.UTC(2026, 0, 15), 'Asia/Tokyo')).toBe('UTC+9');
  });

  it('counts ISO weeks across a year boundary', () => {
    expect(getCalendarStats(Date.UTC(2026, 0, 1, 12), 'UTC')).toEqual({
      week: 1,
      dayOfYear: 1,
      quarter: 1,
      yearProgress: 0,
    });
    expect(getCalendarStats(Date.UTC(2024, 11, 30, 12), 'UTC')).toEqual({
      week: 1,
      dayOfYear: 365,
      quarter: 4,
      yearProgress: 100,
    });
  });

  it('writes a snippet with the moment for each language', () => {
    expect(codeFor('Python', MOMENT)).toContain('epoch = 1784253139');
    expect(codeFor('SQL', MOMENT)).toContain('TO_TIMESTAMP(1784253139)');
    expect(codeFor('JavaScript', MOMENT)).toContain(new Date(MOMENT).toISOString());
  });
});
