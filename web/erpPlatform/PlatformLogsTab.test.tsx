/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const reload = vi.fn();
vi.mock('./api/useErpResource', () => ({
  // A new resource object on every render, as the real hook returns.
  useErpResource: () => ({ data: [], loading: false, error: null, errorStatus: null, reload }),
}));

import { PlatformLogsTab } from './PlatformLogsTab';

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('PlatformLogsTab', () => {
  it('keeps polling every 5s while the filter is being typed in', () => {
    vi.useFakeTimers();
    render(<PlatformLogsTab />);
    fireEvent.click(screen.getByRole('button', { name: /auto-tail/i }));
    const filter = screen.getByPlaceholderText(/filter action/i);
    for (const text of ['s', 'si', 'sig', 'sign']) {
      act(() => {
        vi.advanceTimersByTime(2_000);
      });
      fireEvent.change(filter, { target: { value: text } });
    }
    expect(reload).toHaveBeenCalledTimes(1);
  });
});
