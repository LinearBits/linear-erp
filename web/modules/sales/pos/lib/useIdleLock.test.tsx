/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useHoldIdleLock, useIdleLock } from './useIdleLock';

const lock = vi.fn();
const MINUTE = 60_000;

beforeEach(() => {
  vi.useFakeTimers();
  lock.mockClear();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('useIdleLock', () => {
  it('locks once after the set minutes without a touch', () => {
    renderHook(() => useIdleLock(5, lock));
    vi.advanceTimersByTime(5 * MINUTE - 5_000);
    expect(lock).not.toHaveBeenCalled();
    vi.advanceTimersByTime(5_000);
    expect(lock).toHaveBeenCalledTimes(1);
  });

  it('starts again at every key or tap', () => {
    renderHook(() => useIdleLock(5, lock));
    vi.advanceTimersByTime(4 * MINUTE);
    fireEvent.pointerDown(document.body);
    vi.advanceTimersByTime(4 * MINUTE);
    fireEvent.keyDown(document.body, { key: '1' });
    vi.advanceTimersByTime(4 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
  });

  it('waits while something is in hand, then gives the full time again', () => {
    renderHook(() => useIdleLock(5, lock));
    const hold = renderHook(({ on }) => useHoldIdleLock(on), { initialProps: { on: true } });
    vi.advanceTimersByTime(30 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
    hold.rerender({ on: false });
    vi.advanceTimersByTime(4 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
    vi.advanceTimersByTime(MINUTE);
    expect(lock).toHaveBeenCalledTimes(1);
  });

  it('never locks when the register sets no limit', () => {
    renderHook(() => useIdleLock(0, lock));
    vi.advanceTimersByTime(24 * 60 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
  });
});
