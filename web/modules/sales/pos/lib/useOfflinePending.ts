import { useEffect, useState } from 'react';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  listOfflineEntries,
  syncableCount,
  syncOfflineEntries,
  unsyncedCount,
} from './offlineQueue';

/** A server restart drops no network event, so waiting entries are also retried on a timer. */
const RETRY_MS = 30_000;

/**
 * How many of the register's offline sales and returns still have to reach the
 * server. They are sent again on their own once it answers; what it refuses
 * stays in the queue for the cashier.
 */
export function useOfflinePending(registerId: string) {
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!registerId) return undefined;
    let current = true;
    const refresh = async () => {
      const rows = await listOfflineEntries(registerId);
      if (current) setCount(unsyncedCount(rows));
      return syncableCount(rows) > 0;
    };
    const send = async () => {
      if (!(await refresh()) || !current || navigator.onLine === false) return;
      const result = await syncOfflineEntries(registerId);
      if (result.synced > 0) {
        for (const key of [
          'entity:Sale:',
          'entity:Return:',
          'entity:CashierSession:',
          'pos:shift-report:',
          'pos:till-summary:',
          'pos:stock:',
        ])
          invalidateErpResources(key);
      }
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
  }, [registerId]);
  return [count, setCount] as const;
}
