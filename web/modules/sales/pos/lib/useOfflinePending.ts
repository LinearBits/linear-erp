import { useEffect, useState } from 'react';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  listOfflineEntries,
  syncableCount,
  syncOfflineEntries,
  unsyncedCount,
} from './offlineQueue';
import { invalidateSaleReads } from './saleReads';

/** A server restart drops no network event, so waiting entries are also retried on a timer. */
const RETRY_MS = 30_000;

function startOfflinePendingSync(
  registerId: string,
  onCount: (count: number) => void,
  runtime: AppRuntime,
): () => void {
  let current = true;
  const refresh = async () => {
    const rows = await listOfflineEntries(registerId);
    if (current) onCount(unsyncedCount(rows));
    return syncableCount(rows) > 0;
  };
  const send = async () => {
    if (!(await refresh()) || !current || navigator.onLine === false) return;
    const result = await syncOfflineEntries(registerId, runtime);
    if (result.synced > 0) invalidateSaleReads();
    await refresh();
  };
  // Unsent entries stay queued, and the queue sheet says why.
  const attempt = () => void send().catch(() => undefined);
  attempt();
  window.addEventListener('online', attempt);
  const timer = window.setInterval(attempt, RETRY_MS);
  return () => {
    current = false;
    window.removeEventListener('online', attempt);
    window.clearInterval(timer);
  };
}

/**
 * How many of the register's offline sales and returns still have to reach the
 * server. They are sent again on their own once it answers; what it refuses
 * stays in the queue for the cashier.
 */
export function useOfflinePending(registerId: string) {
  const runtime = useAppRuntime();
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!registerId) return undefined;
    return startOfflinePendingSync(registerId, setCount, runtime);
  }, [registerId, runtime]);
  return [count, setCount] as const;
}
