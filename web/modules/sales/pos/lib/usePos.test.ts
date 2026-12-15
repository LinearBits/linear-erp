// @vitest-environment happy-dom
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests, useErpResource } from '@erp-platform/api/useErpResource';
import { invalidateTills, useHeldError } from './usePos';

describe('useHeldError', () => {
  it('keeps a failure while the read runs again, and drops it once a read succeeds', () => {
    const { result, rerender } = renderHook((read) => useHeldError(read), {
      initialProps: { error: null as string | null, loading: true },
    });
    expect(result.current).toBeNull();
    rerender({ error: 'Offline', loading: false });
    expect(result.current).toBe('Offline');
    rerender({ error: null, loading: true });
    expect(result.current).toBe('Offline');
    rerender({ error: 'Still offline', loading: false });
    expect(result.current).toBe('Still offline');
    rerender({ error: null, loading: true });
    rerender({ error: null, loading: false });
    expect(result.current).toBeNull();
  });
});

describe('invalidateTills', () => {
  it('reads an open shift report and till summary again after a till write', async () => {
    resetErpResourcesForTests();
    const report = vi.fn(async () => 'report');
    const summary = vi.fn(async () => 'summary');
    const { result } = renderHook(() => [
      useErpResource('pos:shift-report:session-1', report),
      useErpResource('pos:till-summary:session-1', summary),
    ]);
    await waitFor(() => expect(result.current[1]?.data).toBe('summary'));
    act(() => invalidateTills());
    await waitFor(() => expect(report).toHaveBeenCalledTimes(2));
    expect(summary).toHaveBeenCalledTimes(2);
  });
});
