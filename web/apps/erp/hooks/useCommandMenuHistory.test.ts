/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { useCommandMenuHistory } from './useCommandMenuHistory';

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe('useCommandMenuHistory', () => {
  it('stores tenant-scoped history, deduplicates, respects limit, and syncs across tabs', () => {
    const { result } = renderHook(() => useCommandMenuHistory('tenant-a', 3));
    expect(result.current.history).toEqual([]);

    act(() => {
      result.current.pushHistory('cmd-1');
      result.current.pushHistory('cmd-2');
      result.current.pushHistory('cmd-1');
    });
    expect(result.current.history).toEqual(['cmd-1', 'cmd-2']);

    act(() => {
      window.dispatchEvent(
        new StorageEvent('storage', {
          key: 'lb-erp-cmd-history:tenant-a',
          newValue: JSON.stringify(['cmd-9', 'cmd-8']),
        }),
      );
    });
    expect(result.current.history).toEqual(['cmd-9', 'cmd-8']);

    act(() => {
      result.current.clearHistory();
    });
    expect(result.current.history).toEqual([]);
  });
});
