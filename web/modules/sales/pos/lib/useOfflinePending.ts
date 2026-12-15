import { useEffect, useState } from 'react';
import { listOfflineEntries, unsyncedCount } from './offlineQueue';

/** How many of the register's offline sales and returns still have to reach the server. */
export function useOfflinePending(registerId: string) {
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!registerId) return undefined;
    let current = true;
    void listOfflineEntries(registerId).then((rows) => {
      if (current) setCount(unsyncedCount(rows));
    });
    return () => {
      current = false;
    };
  }, [registerId]);
  return [count, setCount] as const;
}
