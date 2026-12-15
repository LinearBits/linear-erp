import { afterEach, describe, expect, it } from 'vitest';
import {
  CLOCK_SKEW_THRESHOLD_MS,
  getClockSkewState,
  observeServerDateHeader,
  resetClockSkewForTests,
  subscribeClockSkew,
} from './clockSkew';

afterEach(() => {
  resetClockSkewForTests();
});

describe('clockSkew', () => {
  it('stays unskewed when client and server clocks are within threshold', () => {
    const now = Date.UTC(2026, 11, 14, 12, 0, 0);
    const serverDate = new Date(now - 60_000).toUTCString();
    observeServerDateHeader(serverDate, now);
    expect(getClockSkewState().skewed).toBe(false);
    expect(getClockSkewState().driftMinutes).toBe(0);
  });

  it('flags skew and notifies subscribers when drift exceeds 5 minutes', () => {
    const events: boolean[] = [];
    const unsubscribe = subscribeClockSkew(() => events.push(getClockSkewState().skewed));
    const now = Date.UTC(2026, 11, 14, 12, 10, 0);
    const serverDate = new Date(now - (CLOCK_SKEW_THRESHOLD_MS + 120_000)).toUTCString();
    observeServerDateHeader(serverDate, now);
    expect(getClockSkewState().skewed).toBe(true);
    expect(getClockSkewState().driftMinutes).toBe(7);
    expect(events).toEqual([true]);
    unsubscribe();
  });

  it('ignores invalid or empty Date headers', () => {
    observeServerDateHeader(null);
    observeServerDateHeader('not-a-date');
    expect(getClockSkewState().driftMs).toBeNull();
  });
});
