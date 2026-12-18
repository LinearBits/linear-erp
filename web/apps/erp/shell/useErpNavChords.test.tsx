/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ErpChordHud } from './ErpChordHud';
import { useErpNavChords } from './useErpNavChords';

vi.mock('@/lib/navigation/appRoute', () => ({ navigateToAppUrl: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function Harness() {
  const state = useErpNavChords(new Set(['sales', 'finance']));
  return <ErpChordHud pending={state.pending} chords={state.chords} />;
}

describe('useErpNavChords', () => {
  it('opens the chord HUD on g and navigates on second key', () => {
    render(<Harness />);
    expect(screen.queryByText('Go to…')).toBeNull();

    act(() => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'g', bubbles: true, cancelable: true }),
      );
    });
    expect(screen.getByText('Go to…')).toBeTruthy();

    act(() => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 's', bubbles: true, cancelable: true }),
      );
    });
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/sales');
    expect(screen.queryByText('Go to…')).toBeNull();
  });

  it('cancels the pending chord on Escape', () => {
    render(<Harness />);
    act(() => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'g', bubbles: true, cancelable: true }),
      );
    });
    expect(screen.getByText('Go to…')).toBeTruthy();

    act(() => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
      );
    });
    expect(screen.queryByText('Go to…')).toBeNull();
    expect(navigateToAppUrl).not.toHaveBeenCalled();
  });

  it('auto-dismisses after the timeout and on outside pointer clicks', () => {
    vi.useFakeTimers();
    try {
      render(<Harness />);
      act(() => {
        window.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'g', bubbles: true, cancelable: true }),
        );
      });
      expect(screen.getByText('Go to…')).toBeTruthy();

      act(() => {
        vi.advanceTimersByTime(1900);
      });
      expect(screen.queryByText('Go to…')).toBeNull();

      act(() => {
        window.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'g', bubbles: true, cancelable: true }),
        );
      });
      expect(screen.getByText('Go to…')).toBeTruthy();

      act(() => {
        window.dispatchEvent(new Event('pointerdown', { bubbles: true }));
      });
      expect(screen.queryByText('Go to…')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});
