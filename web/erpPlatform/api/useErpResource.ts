import { useCallback, useEffect, useRef, useSyncExternalStore } from 'react';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { subscribeAccountSession } from '@/lib/session/accountSession';
import {
  currentAccountScope,
  currentSelection,
  currentSessionScope,
  subscribeErpSession,
} from './session';

/**
 * A small keyed read cache for ERP data — dedupes concurrent reads, keeps
 * results across remounts, re-reads what a write touched, and refreshes entries
 * older than a minute on mount, scoped to account, session, tenant, and company.
 */

interface Entry {
  readonly data: unknown;
  readonly error: string | null;
  /** The failed read's HTTP status (403: the role may not see it), when it had one. */
  readonly errorStatus?: number | null;
  readonly loading: boolean;
  readonly at: number;
  /** When the last successful read finished; kept through later reloads and failures. */
  readonly okAt: number | null;
  /** The latest failure, kept while a reload is in flight; cleared by a success. */
  readonly lastError: string | null;
  /** The latest failure's HTTP status, kept and cleared as `lastError` is. */
  readonly lastErrorStatus: number | null;
}

const EMPTY: Entry = {
  data: undefined,
  error: null,
  loading: true,
  at: 0,
  okAt: null,
  lastError: null,
  lastErrorStatus: null,
};

const FRESH_MS = 60_000;
const MAX_ENTRIES = 400;

interface ErpResourceStore {
  readonly entries: Map<string, Entry>;
  readonly revisions: Map<string, number>;
  readonly inflight: Map<string, AbortController>;
  readonly stale: Set<string>;
  readonly listeners: Map<string, Set<() => void>>;
  observedAccountScope: string;
}

const ERP_RESOURCE_TOKEN = createRuntimeToken<ErpResourceStore>('erp:resource-cache');

function dropAll(store: ErpResourceStore): void {
  for (const controller of store.inflight.values()) controller.abort();
  store.inflight.clear();
  store.entries.clear();
  store.revisions.clear();
  store.stale.clear();
}

function notifyAll(store: ErpResourceStore): void {
  for (const set of store.listeners.values()) {
    for (const listener of set) listener();
  }
}

function syncAccountScope(store: ErpResourceStore): void {
  const nextScope = currentAccountScope();
  if (nextScope === store.observedAccountScope) return;
  store.observedAccountScope = nextScope;
  dropAll(store);
}

function keyOf(full: string): string {
  return full.split('|').slice(2).join('|');
}

/** Drops the oldest unwatched entries once the cache outgrows its cap. */
function evict(store: ErpResourceStore): void {
  if (store.entries.size <= MAX_ENTRIES) return;
  const idle = [...store.entries.entries()]
    .filter(([full]) => !store.listeners.get(full)?.size && !store.inflight.has(full))
    .sort(([, a], [, b]) => a.at - b.at);
  for (const [full] of idle.slice(0, store.entries.size - MAX_ENTRIES)) {
    store.entries.delete(full);
    store.revisions.delete(full);
    store.stale.delete(full);
  }
}

function write(store: ErpResourceStore, full: string, entry: Entry): number {
  const rev = (store.revisions.get(full) ?? 0) + 1;
  store.revisions.set(full, rev);
  store.entries.set(full, entry);
  for (const listener of store.listeners.get(full) ?? []) listener();
  return rev;
}

function cancelRead(store: ErpResourceStore, full: string): boolean {
  const controller = store.inflight.get(full);
  if (!controller) return false;
  store.inflight.delete(full);
  controller.abort();
  return true;
}

function invalidateStore(store: ErpResourceStore, prefixes: readonly string[]): void {
  for (const full of store.entries.keys()) {
    const key = keyOf(full);
    if (!key.startsWith('refs:') && !prefixes.some((prefix) => key.startsWith(prefix))) continue;
    store.stale.add(full);
    cancelRead(store, full);
    const current = store.entries.get(full);
    if (current) write(store, full, { ...current });
  }
}

function getStore(runtime: AppRuntime): ErpResourceStore {
  return runtime.get(ERP_RESOURCE_TOKEN, (rt) => {
    const store: ErpResourceStore = {
      entries: new Map(),
      revisions: new Map(),
      inflight: new Map(),
      stale: new Set(),
      listeners: new Map(),
      observedAccountScope: currentAccountScope(),
    };
    rt.onAccountReset(() => {
      store.observedAccountScope = currentAccountScope();
      dropAll(store);
      notifyAll(store);
    });
    return store;
  });
}

/**
 * Test-only: forgets every cached read (aborting reads in flight), so a test
 * of a first load, or a first-load failure, need not run first in its file.
 */
export function resetErpResourcesForTests(runtime: AppRuntime = currentAppRuntime()): void {
  const store = getStore(runtime);
  store.observedAccountScope = currentAccountScope();
  dropAll(store);
  notifyAll(store);
}

function currentWorkspaceScope(): string {
  const selection = currentSelection();
  return `${currentAccountScope()}/${currentSessionScope()}/${selection?.tenantId ?? '-'}/${selection?.companyId ?? '-'}`;
}

function statusOf(err: unknown): number | null {
  const status = (err as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status > 0 ? status : null;
}

function start<T>(
  store: ErpResourceStore,
  full: string,
  load: (signal: AbortSignal) => Promise<T>,
): void {
  if (store.inflight.has(full)) return;
  store.stale.delete(full);
  const controller = new AbortController();
  store.inflight.set(full, controller);
  const previous = store.entries.get(full);
  write(store, full, {
    data: previous?.data,
    error: null,
    loading: true,
    at: previous?.at ?? 0,
    okAt: previous?.okAt ?? null,
    lastError: previous?.lastError ?? null,
    lastErrorStatus: previous?.lastErrorStatus ?? null,
  });
  const request = (async () => load(controller.signal))();
  void request.then(
    (data) => {
      if (store.inflight.get(full) !== controller) return;
      store.inflight.delete(full);
      const now = Date.now();
      write(store, full, {
        data,
        error: null,
        loading: false,
        at: now,
        okAt: now,
        lastError: null,
        lastErrorStatus: null,
      });
      evict(store);
    },
    (err: unknown) => {
      if (store.inflight.get(full) !== controller) return;
      store.inflight.delete(full);
      if (controller.signal.aborted) return;
      const message =
        err instanceof Error && err.message ? err.message : 'Could not load this data.';
      const status = statusOf(err);
      const retained =
        status === 401 || status === 403 || status === 404 || status === 410 ? undefined : previous;
      write(store, full, {
        data: retained?.data,
        error: message,
        errorStatus: status,
        loading: false,
        at: Date.now(),
        okAt: retained?.okAt ?? null,
        lastError: message,
        lastErrorStatus: status,
      });
      evict(store);
    },
  );
}

export interface ErpResource<T> {
  readonly data: T | undefined;
  readonly error: string | null;
  /** HTTP status of the failed read, when it had one. */
  readonly errorStatus: number | null;
  readonly loading: boolean;
  readonly reload: () => void;
  /** When the data on screen was last read successfully (epoch ms); null before the first success. */
  readonly updatedAt?: number | null | undefined;
  /**
   * The latest failure until a read succeeds: unlike `error`, it stays while a
   * reload is in flight, so a quiet notice for a failed background refresh
   * (a poll) stays mounted instead of leaving and returning on every retry.
   */
  readonly lastError?: string | null | undefined;
  /**
   * `lastError`'s HTTP status: unlike `errorStatus`, it stays while a reload
   * is in flight, so a refused read still reads as refused during a refresh.
   */
  readonly lastErrorStatus?: number | null | undefined;
  /**
   * `data` is still the answer to the previous key (`keepPrevious`) while this
   * key's first read runs: show it, but offer nothing that acts on it.
   */
  readonly previous?: boolean | undefined;
}

/** Returned by `useErpResource`; adds optimistic mutation while keeping `ErpResource<T>` covariant. */
export interface ErpResourceHandle<T> extends ErpResource<T> {
  /**
   * Applies an immediate optimistic value for this key, runs `commit`, and
   * automatically restores the previous cache entry if `commit` rejects.
   */
  readonly mutateOptimistic: <R = T | void>(
    next: T | ((previous: T | undefined) => T),
    commit: () => Promise<R>,
    options?: { readonly revalidate?: boolean },
  ) => Promise<R>;
}

interface HeldAnswer {
  readonly scope: string;
  readonly group: string;
  readonly data: unknown;
  readonly okAt: number | null;
}

/**
 * Reads `key` through `load`; `key: null` skips the read. `unscoped` reads
 * belong to the LinearBits account rather than the open workspace.
 *
 * `keepPrevious` names what the keys have in common (one entity's list): when
 * the key changes to another page or filter of it, `data` stays the last
 * answer, marked `previous`, until the new one arrives. It never crosses to
 * another name or workspace, and a failed read ends it.
 */
export function useErpResource<T>(
  key: string | null,
  load: (signal: AbortSignal) => Promise<T>,
  options: {
    readonly unscoped?: boolean;
    readonly keepPrevious?: string | undefined;
    readonly refetchIntervalMs?: number | undefined;
    readonly enabled?: boolean | undefined;
  } = {},
): ErpResourceHandle<T> {
  const runtime = useAppRuntime();
  const store = getStore(runtime);
  const unscoped = options.unscoped === true;
  const subscribeScope = useCallback(
    (listener: () => void) => {
      syncAccountScope(store);
      const unsubscribeAccount = subscribeAccountSession(() => {
        syncAccountScope(store);
        listener();
      });
      if (unscoped) return unsubscribeAccount;
      const unsubscribeWorkspace = subscribeErpSession(listener);
      return () => {
        unsubscribeAccount();
        unsubscribeWorkspace();
      };
    },
    [store, unscoped],
  );
  const getScope = unscoped ? currentAccountScope : currentWorkspaceScope;
  const scope = useSyncExternalStore(subscribeScope, getScope, getScope);
  const full = key === null || options.enabled === false ? null : `${scope}|*|${key}`;
  const loadRef = useRef(load);
  loadRef.current = load;
  const subscribe = useCallback(
    (listener: () => void) => {
      if (!full) return () => undefined;
      let set = store.listeners.get(full);
      if (!set) store.listeners.set(full, (set = new Set()));
      set.add(listener);
      return () => {
        set.delete(listener);
        if (set.size === 0) {
          store.listeners.delete(full);
          if (cancelRead(store, full)) store.stale.add(full);
          evict(store);
        }
      };
    },
    [store, full],
  );
  const entry = useSyncExternalStore(
    subscribe,
    () => (full ? (store.entries.get(full) ?? EMPTY) : EMPTY),
    () => EMPTY,
  );
  useEffect(() => {
    if (!full) return;
    const current = store.entries.get(full);
    if (current && !current.loading && Date.now() - current.at > FRESH_MS) store.stale.add(full);
    if (!store.entries.has(full) || store.stale.has(full)) start(store, full, load);
    // `load` is keyed by `key`: a new closure for the same key is the same read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [store, full, entry]);
  const reload = useCallback(() => {
    if (!full) return;
    cancelRead(store, full);
    start(store, full, loadRef.current);
  }, [store, full]);
  const refetchIntervalMs = options.refetchIntervalMs;
  useEffect(() => {
    if (!full || !refetchIntervalMs || refetchIntervalMs <= 0) return;
    const id = window.setInterval(() => {
      if (typeof document !== 'undefined' && document.hidden) return;
      if (!store.inflight.has(full)) start(store, full, loadRef.current);
    }, refetchIntervalMs);
    return () => window.clearInterval(id);
  }, [store, full, refetchIntervalMs]);
  const mutateOptimistic = useCallback(
    async <R = T | void>(
      next: T | ((previous: T | undefined) => T),
      commit: () => Promise<R>,
      opts: { readonly revalidate?: boolean } = {},
    ): Promise<R> => {
      if (!full) return commit();
      cancelRead(store, full);
      const snapshot = store.entries.get(full);
      const previousData = snapshot?.data as T | undefined;
      const optimisticData =
        typeof next === 'function' ? (next as (prev: T | undefined) => T)(previousData) : next;
      const now = Date.now();
      const optimisticRev = write(store, full, {
        data: optimisticData,
        error: null,
        loading: false,
        at: now,
        okAt: snapshot?.okAt ?? now,
        lastError: null,
        lastErrorStatus: null,
      });
      try {
        const result = await commit();
        if (opts.revalidate !== false) {
          cancelRead(store, full);
          store.stale.add(full);
          start(store, full, loadRef.current);
        }
        return result;
      } catch (err) {
        if (store.revisions.get(full) === optimisticRev) {
          if (snapshot) {
            write(store, full, snapshot);
            if (snapshot.loading) {
              store.stale.add(full);
              start(store, full, loadRef.current);
            }
          } else {
            store.entries.delete(full);
            store.revisions.delete(full);
            for (const listener of store.listeners.get(full) ?? []) listener();
          }
        } else {
          cancelRead(store, full);
          store.stale.add(full);
          start(store, full, loadRef.current);
        }
        throw err;
      }
    },
    [store, full],
  );
  const group = options.keepPrevious;
  const answered = useRef<HeldAnswer | null>(null);
  const failed = entry.error !== null || entry.lastError !== null;
  useEffect(() => {
    if (!full || group === undefined || failed) answered.current = null;
    else if (entry.data !== undefined)
      answered.current = { scope, group, data: entry.data, okAt: entry.okAt };
  }, [full, group, failed, scope, entry]);
  const last = answered.current;
  const held =
    full !== null &&
    entry.data === undefined &&
    entry.loading &&
    !failed &&
    last?.scope === scope &&
    last.group === group
      ? last
      : null;
  return {
    data: (held ? held.data : entry.data) as T | undefined,
    error: entry.error,
    errorStatus: entry.errorStatus ?? null,
    loading: full !== null && entry.loading,
    reload,
    mutateOptimistic,
    updatedAt: held ? held.okAt : entry.okAt,
    lastError: entry.lastError,
    lastErrorStatus: entry.lastErrorStatus,
    ...(held ? { previous: true } : {}),
  };
}

/**
 * Marks every cached read whose key starts with one of `prefixes` stale (plus the
 * reference-label reads); mounted readers re-read at once, unmounted ones on
 * their next mount.
 */
export function invalidateErpResources(...prefixes: readonly string[]): void {
  invalidateStore(getStore(currentAppRuntime()), prefixes);
}

export function invalidateErpResourcesInRuntime(
  runtime: AppRuntime,
  ...prefixes: readonly string[]
): void {
  invalidateStore(getStore(runtime), prefixes);
}
