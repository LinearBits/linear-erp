import { useEffect, useRef, useSyncExternalStore } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { listOnlineOrders, type OnlineOrder } from '../lib/onlineOrders';

const BUSY_MS = 20_000;
/** While the ordering page is closed and nothing waits: only to notice that it opened. */
const QUIET_MS = 5 * 60_000;

function subscribeVisible(listener: () => void): () => void {
  document.addEventListener('visibilitychange', listener);
  return () => document.removeEventListener('visibilitychange', listener);
}

/** How long to wait before looking again: longer after each failure, up to five minutes. */
export function onlineOrdersWait(busy: boolean, failures: number): number {
  return Math.min(QUIET_MS, (busy ? BUSY_MS : QUIET_MS) * 2 ** Math.min(failures, 10));
}

const NONE: readonly OnlineOrder[] = [];

/**
 * The online orders this till can take, read again by themselves while the till
 * is on screen, connected and in use (a locked till shows no register, so it
 * reads nothing). Says so when a new one comes in.
 */
export function useOnlineOrders(
  /** Empty before a till is open: the orders of every branch the person works in. */
  registerId: string,
  /** The till serves tables and has a connection. */
  enabled: boolean,
) {
  const toast = useToast();
  const visible = useSyncExternalStore(
    subscribeVisible,
    () => document.visibilityState !== 'hidden',
    () => true,
  );
  const { data, error, lastError, loading, reload, updatedAt } = useErpResource(
    enabled ? `pos:online-orders:${registerId}` : null,
    (signal) => listOnlineOrders(registerId, signal),
  );
  const orders = data?.orders ?? NONE;
  const busy = data === undefined || data.open || orders.length > 0;

  const failures = useRef(0);
  const readAt = useRef(0);
  useEffect(() => {
    if (!enabled || loading) return undefined;
    readAt.current = Date.now();
    failures.current = lastError ? failures.current + 1 : 0;
    return undefined;
  }, [enabled, loading, lastError, updatedAt]);
  useEffect(() => {
    if (!enabled || loading || !visible) return undefined;
    const due = readAt.current + onlineOrdersWait(busy, failures.current) - Date.now();
    const timer = window.setTimeout(reload, Math.max(0, due));
    return () => window.clearTimeout(timer);
  }, [enabled, loading, visible, busy, updatedAt, reload]);

  const seen = useRef<{ readonly at: string; readonly ids: ReadonlySet<string> } | null>(null);
  useEffect(() => {
    if (!data) return;
    const known = seen.current?.at === registerId ? seen.current.ids : null;
    seen.current = { at: registerId, ids: new Set(data.orders.map((o) => o.id)) };
    const came = known
      ? data.orders.filter((o) => o.status === 'new' && !known.has(o.id)).length
      : 0;
    if (came > 0) toast.push(countOf(came, 'new online order'), 'info');
  }, [data, registerId, toast]);

  return {
    orders,
    prepMinutes: data?.prep_minutes ?? 0,
    /** Waiting for an answer. */
    waiting: orders.filter((o) => o.status === 'new').length,
    /** The till has something to show: the page takes orders, or some are under way. */
    shown: enabled && data !== undefined && (data.open || orders.length > 0),
    loaded: data !== undefined,
    error,
    reload,
  };
}

export type OnlineOrders = ReturnType<typeof useOnlineOrders>;
