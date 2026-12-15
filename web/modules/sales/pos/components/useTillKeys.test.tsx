// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { useTillKeys } from './useTillKeys';

function press(key: string, init: KeyboardEventInit = {}): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, cancelable: true, ...init });
  window.dispatchEvent(event);
  return event;
}

describe('useTillKeys', () => {
  it('takes payment on F9 and parks on F4, leaving other keys alone', () => {
    const onPay = vi.fn();
    const onPark = vi.fn();
    const { unmount } = renderHook(() => useTillKeys(true, { onPay, onPark }));
    expect(press('F9').defaultPrevented).toBe(true);
    expect(press('F4').defaultPrevented).toBe(true);
    expect(press('F5').defaultPrevented).toBe(false);
    expect(onPay).toHaveBeenCalledTimes(1);
    expect(onPark).toHaveBeenCalledTimes(1);
    unmount();
    press('F9');
    expect(onPay).toHaveBeenCalledTimes(1);
  });

  it('does nothing while a panel covers the till or with a modifier held', () => {
    const onPay = vi.fn();
    const onPark = vi.fn();
    const { rerender } = renderHook(({ enabled }) => useTillKeys(enabled, { onPay, onPark }), {
      initialProps: { enabled: false },
    });
    press('F9');
    rerender({ enabled: true });
    press('F9', { ctrlKey: true });
    press('F4', { altKey: true });
    expect(onPay).not.toHaveBeenCalled();
    expect(onPark).not.toHaveBeenCalled();
  });
});
