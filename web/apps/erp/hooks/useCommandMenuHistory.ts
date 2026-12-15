import { useCallback, useEffect, useState } from 'react';

function resolveHistoryKey(tenantId?: string | null): string {
  const scope = typeof tenantId === 'string' && tenantId.trim() ? tenantId.trim() : 'default';
  return `lb-erp-cmd-history:${scope}`;
}

function parseHistory(raw: string | null, limit: number): readonly string[] {
  if (!raw || limit <= 0) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((v): v is string => typeof v === 'string' && v.length > 0).slice(0, limit);
  } catch {
    return [];
  }
}

/**
 * Tenant-scoped recent command palette history with cross-tab `storage` sync
 * (ported from archived linear-erp Supabase `useCommandMenuHistoryKeys`, C01 / SP-42).
 */
export function useCommandMenuHistory(tenantId?: string | null, maxHistory = 6) {
  const storageKey = resolveHistoryKey(tenantId);
  const limit = Math.max(0, Math.trunc(maxHistory));

  const [history, setHistory] = useState<readonly string[]>(() => {
    try {
      return typeof window !== 'undefined'
        ? parseHistory(window.localStorage.getItem(storageKey), limit)
        : [];
    } catch {
      return [];
    }
  });

  useEffect(() => {
    try {
      setHistory(
        typeof window !== 'undefined'
          ? parseHistory(window.localStorage.getItem(storageKey), limit)
          : [],
      );
    } catch {
      setHistory([]);
    }
  }, [storageKey, limit]);

  useEffect(() => {
    if (typeof window === 'undefined') return undefined;
    const onStorage = (event: StorageEvent) => {
      if (event.key === storageKey) {
        setHistory(parseHistory(event.newValue, limit));
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [storageKey, limit]);

  const pushHistory = useCallback(
    (commandId: string) => {
      if (!commandId || limit <= 0) return;
      let current: readonly string[] = [];
      try {
        current =
          typeof window !== 'undefined'
            ? parseHistory(window.localStorage.getItem(storageKey), limit)
            : [];
      } catch {
        current = [];
      }
      const next = [commandId, ...current.filter((id) => id !== commandId)].slice(0, limit);
      try {
        if (typeof window !== 'undefined') {
          window.localStorage.setItem(storageKey, JSON.stringify(next));
        }
      } catch {
        // Private browsing / quota full
      }
      setHistory(next);
    },
    [storageKey, limit],
  );

  const clearHistory = useCallback(() => {
    try {
      if (typeof window !== 'undefined') {
        window.localStorage.removeItem(storageKey);
      }
    } catch {
      // Ignore
    }
    setHistory([]);
  }, [storageKey]);

  return { history, pushHistory, clearHistory };
}
