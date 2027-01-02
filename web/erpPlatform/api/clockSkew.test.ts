/** @vitest-environment happy-dom */
import { beforeEach, describe, expect, it } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import {
  CLOCK_SKEW_THRESHOLD_MS,
  getClockSkewState,
  listenForClockSkewEvents,
  observeServerDateHeader,
  resetClockSkewForTests,
  subscribeClockSkew,
} from './clockSkew';

let runtime: AppRuntime;

beforeEach(() => {
  runtime = createAppRuntime();
  resetClockSkewForTests(runtime);
});

describe('clockSkew', () => {
  it('stays unskewed when client and server clocks are within threshold', () => {
    const now = Date.UTC(2026, 11, 14, 12, 0, 0);
    const serverDate = new Date(now - 60_000).toUTCString();
    observeServerDateHeader(serverDate, now, runtime);
    expect(getClockSkewState(runtime).skewed).toBe(false);
    expect(getClockSkewState(runtime).driftMinutes).toBe(0);
  });

  it('flags skew and notifies subscribers when drift exceeds 5 minutes', () => {
    const events: boolean[] = [];
    const unsubscribe = subscribeClockSkew(
      () => events.push(getClockSkewState(runtime).skewed),
      runtime,
    );
    const now = Date.UTC(2026, 11, 14, 12, 10, 0);
    const serverDate = new Date(now - (CLOCK_SKEW_THRESHOLD_MS + 120_000)).toUTCString();
    observeServerDateHeader(serverDate, now, runtime);
    expect(getClockSkewState(runtime).skewed).toBe(true);
    expect(getClockSkewState(runtime).driftMinutes).toBe(7);
    expect(events).toEqual([true]);
    unsubscribe();
  });

  it('ignores invalid or empty Date headers', () => {
    observeServerDateHeader(null, Date.now(), runtime);
    observeServerDateHeader('not-a-date', Date.now(), runtime);
    expect(getClockSkewState(runtime).driftMs).toBeNull();
  });

  it('broadcasts HTTP Date skew samples to isolated runtimes listening for events', () => {
    const isolated = createAppRuntime();
    resetClockSkewForTests(isolated);
    const stop = listenForClockSkewEvents(isolated);
    try {
      const now = Date.UTC(2026, 11, 14, 12, 10, 0);
      const serverDate = new Date(now - (CLOCK_SKEW_THRESHOLD_MS + 180_000)).toUTCString();
      observeServerDateHeader(serverDate, now);
      expect(getClockSkewState(isolated).skewed).toBe(true);
      expect(getClockSkewState(isolated).driftMinutes).toBe(8);
    } finally {
      stop();
      resetClockSkewForTests(isolated);
    }
  });
});
