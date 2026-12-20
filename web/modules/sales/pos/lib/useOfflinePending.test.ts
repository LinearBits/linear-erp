// @vitest-environment happy-dom
import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { useOfflinePending } from './useOfflinePending';

const h = vi.hoisted(() => ({ rows: [] as { status: string }[], sync: vi.fn() }));

vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('./offlineQueue', () => {
  const pending = (rows: readonly { status: string }[]) =>
    rows.filter((r) => r.status === 'pending').length;
  return {
    listOfflineEntries: async () => h.rows,
    syncableCount: pending,
    unsyncedCount: (rows: readonly { status: string }[]) =>
      rows.filter((r) => r.status !== 'synced').length,
    syncOfflineEntries: h.sync,
  };
});

let online = true;
beforeEach(() => {
  online = true;
  vi.spyOn(navigator, 'onLine', 'get').mockImplementation(() => online);
  h.rows = [{ status: 'pending' }];
  h.sync.mockReset().mockImplementation(async () => {
    h.rows = [{ status: 'synced' }];
    return { synced: 1, conflicts: 0, remaining: 0 };
  });
});
afterEach(() => vi.restoreAllMocks());

it('sends waiting sales by itself once the network is back', async () => {
  online = false;
  const { result } = renderHook(() => useOfflinePending('r1'));
  await waitFor(() => expect(result.current[0]).toBe(1));
  expect(h.sync).not.toHaveBeenCalled();
  online = true;
  act(() => void window.dispatchEvent(new Event('online')));
  await waitFor(() => expect(result.current[0]).toBe(0));
  expect(h.sync).toHaveBeenCalledTimes(1);
});

it('leaves a refused sale for the cashier instead of sending it again', async () => {
  h.rows = [{ status: 'conflict' }];
  const { result } = renderHook(() => useOfflinePending('r1'));
  await waitFor(() => expect(result.current[0]).toBe(1));
  expect(h.sync).not.toHaveBeenCalled();
});
