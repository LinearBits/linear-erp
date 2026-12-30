import { describe, expect, it } from 'vitest';
import { epochSummary, momentSearch, readStoredEpoch, sharedEpochLink } from './epoch-storage';
import { epochKey } from './sidebar-tools';

function reader(entries: Record<string, string>) {
  return (key: string) => entries[key] ?? null;
}

describe('epoch storage', () => {
  it('reads valid preferences, cities and recents, dropping what is not valid', () => {
    const stored = readStoredEpoch(
      reader({
        [epochKey('epoc-prefs')]: JSON.stringify({
          unit: 'milliseconds',
          zone: 'Asia/Tokyo',
          language: 'Go',
        }),
        [epochKey('epoc-zones')]: JSON.stringify(['Europe/Paris', 'Not/AZone', 4]),
        [epochKey('epoc-recents')]: JSON.stringify([1, 'x', 2, 3, 4, 5, 6, 7]),
      }),
    );
    expect(stored).toEqual({
      unit: 'milliseconds',
      zone: 'Asia/Tokyo',
      language: 'Go',
      customZones: ['Europe/Paris'],
      recents: [1, 2, 3, 4, 5, 6],
    });
  });

  it('drops recent moments that no Date can hold', () => {
    const stored = readStoredEpoch(
      reader({ [epochKey('epoc-recents')]: JSON.stringify([1e16, 5, -8.64e15]) }),
    );
    expect(stored).toEqual({ recents: [5, -8.64e15] });
  });

  it('keeps what it read before a corrupt entry and ignores the rest', () => {
    const stored = readStoredEpoch(
      reader({
        [epochKey('epoc-prefs')]: JSON.stringify({ unit: 'seconds', zone: 'Mars/Base' }),
        [epochKey('epoc-zones')]: '{not json',
        [epochKey('epoc-recents')]: JSON.stringify([1]),
      }),
    );
    expect(stored).toEqual({ unit: 'seconds' });
    expect(
      readStoredEpoch(() => {
        throw new Error('blocked');
      }),
    ).toEqual({});
  });

  it('reads a shared link in seconds or milliseconds, and only a real zone', () => {
    expect(sharedEpochLink('?t=1700000000&z=Europe%2FLondon')).toEqual({
      zone: 'Europe/London',
      moment: { ms: 1700000000000, unit: 'seconds' },
    });
    expect(sharedEpochLink('?t=1700000000123&z=Nowhere')).toEqual({
      zone: null,
      moment: { ms: 1700000000123, unit: 'milliseconds' },
    });
    expect(sharedEpochLink('?t=12abc')).toEqual({ zone: null, moment: null });
  });

  it('summarizes the moment with its world clock', () => {
    const text = epochSummary(0, 'UTC', [{ id: 'Asia/Tokyo', city: 'Tokyo' }]);
    expect(text).toBe(
      [
        'epocTime — Thursday, January 1, 1970, 00:00:00 (UTC+0)',
        'Unix: 0 (ms: 0)',
        'ISO: 1970-01-01T00:00:00.000Z',
        '',
        'World clock:',
        '- Tokyo: 09:00 (UTC+9)',
      ].join('\n'),
    );
  });

  it('preserves milliseconds in links even around the Unix epoch and at Date limits', () => {
    for (const ms of [-5, 123, 1700000000123, 8640000000000000]) {
      expect(sharedEpochLink(momentSearch(ms, 'Asia/Tokyo'))).toEqual({
        zone: 'Asia/Tokyo',
        moment: { ms, unit: 'milliseconds' },
      });
    }
    expect(sharedEpochLink('?t=9999999999999999&unit=ms').moment).toBeNull();
  });
});
