/** @vitest-environment happy-dom */
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useWideScreen } from './useWideScreen';

const original = window.matchMedia;

afterEach(() => {
  cleanup();
  window.matchMedia = original;
});

function fakeMedia(initial: boolean) {
  const listeners = new Set<() => void>();
  const query = {
    matches: initial,
    addEventListener: (_: string, listener: () => void) => listeners.add(listener),
    removeEventListener: (_: string, listener: () => void) => listeners.delete(listener),
  };
  window.matchMedia = vi.fn(() => query as unknown as MediaQueryList);
  return {
    listeners,
    set(next: boolean) {
      query.matches = next;
      for (const listener of listeners) listener();
    },
  };
}

describe('useWideScreen', () => {
  it('follows the lg breakpoint as the viewport changes', () => {
    const media = fakeMedia(true);
    const { result, unmount } = renderHook(() => useWideScreen());
    expect(result.current).toBe(true);
    expect(window.matchMedia).toHaveBeenCalledWith('(min-width: 1024px)');

    act(() => media.set(false));
    expect(result.current).toBe(false);

    unmount();
    expect(media.listeners.size).toBe(0);
  });

  it('reads as narrow where matchMedia is missing', () => {
    window.matchMedia = undefined as unknown as typeof window.matchMedia;
    expect(renderHook(() => useWideScreen()).result.current).toBe(false);
  });
});
