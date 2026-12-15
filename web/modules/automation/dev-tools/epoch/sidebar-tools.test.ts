import { afterEach, describe, expect, it } from 'vitest';
import { batchCsv, computeDuration, sanitizeBookmarks, sanitizeCountdowns } from './sidebar-tools';

describe('batchCsv', () => {
  it('quotes each input, doubling inner quotes, and leaves unparsed cells empty', () => {
    expect(
      batchCsv([
        { input: '1700000000', ms: 1700000000000, iso: '2023-11-14T22:13:20.000Z' },
        { input: 'say "hi", later', ms: null, iso: null },
      ]),
    ).toBe(
      [
        'input,iso,unix_seconds',
        '"1700000000",2023-11-14T22:13:20.000Z,1700000000',
        '"say ""hi"", later",,',
      ].join('\n'),
    );
  });
});

describe('stored moments', () => {
  it('drops bookmarks and countdowns whose moment no Date can hold', () => {
    const bookmark = { id: 'a', label: 'ok', moment: 0, zone: 'UTC' };
    expect(sanitizeBookmarks([bookmark, { ...bookmark, id: 'b', moment: 1e16 }])).toEqual([
      bookmark,
    ]);
    const countdown = { id: 'c', label: 'ok', target: 0, alarm: false };
    expect(sanitizeCountdowns([countdown, { ...countdown, id: 'd', target: -1e16 }])).toEqual([
      countdown,
    ]);
  });
});

describe('computeDuration', () => {
  const original = process.env.TZ;
  afterEach(() => {
    if (original === undefined) delete process.env.TZ;
    else process.env.TZ = original;
  });

  it('steps calendar months on the wall clock the inputs were typed in', () => {
    // Datetime-local inputs are local times; 05:00 in Tokyo is still the previous UTC day.
    process.env.TZ = 'Asia/Tokyo';
    const result = computeDuration(
      new Date(2026, 2, 1, 5).getTime(),
      new Date(2026, 2, 31, 5).getTime(),
    );
    expect([result.years, result.months, result.days, result.hours]).toEqual([0, 0, 30, 0]);
  });

  it('counts whole months across a daylight-saving change', () => {
    process.env.TZ = 'America/New_York';
    const result = computeDuration(
      new Date(2026, 0, 15).getTime(),
      new Date(2026, 3, 15).getTime(),
    );
    expect([result.months, result.days, result.hours]).toEqual([3, 0, 0]);
  });
});
