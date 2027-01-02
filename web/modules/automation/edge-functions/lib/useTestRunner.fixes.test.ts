// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

const toast = vi.hoisted(() => ({ push: vi.fn() }));
const callErpFunction = vi.hoisted(() =>
  vi.fn<(name: string, args: unknown) => Promise<unknown>>(),
);

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => toast,
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));

import { useTestRunner } from './useTestRunner';

describe('useTestRunner stale clearResult guard', () => {
  it('suppresses toast and run history when clearResult is called mid-invocation', async () => {
    let resolveRun!: (v: unknown) => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveRun = resolve;
        }),
    );
    const { result } = renderHook(() => useTestRunner());
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.invoke('old-fn');
    });
    act(() => result.current.clearResult());
    await act(async () => {
      resolveRun({ ok: true });
      await pending;
    });
    expect(result.current.result).toBeNull();
    expect(result.current.history).toHaveLength(1);
    expect(result.current.history[0]?.name).toBe('old-fn');
    expect(toast.push).not.toHaveBeenCalled();
  });
});
