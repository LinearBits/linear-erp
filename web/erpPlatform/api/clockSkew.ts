import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';

/**
 * Passive client-vs-server clock-skew observer.
 *
 * Samples the HTTP `Date` response header from API responses without making
 * extra network requests. If absolute drift exceeds `CLOCK_SKEW_THRESHOLD_MS`
 * (5 minutes), the shell displays a dismissible `ClockSkewBanner` to warn about
 * timestamp, auth, and audit-trail inaccuracies.
 */

export const CLOCK_SKEW_THRESHOLD_MS = 5 * 60 * 1000;

export interface ClockSkewSnapshot {
  readonly skewed: boolean;
  /** Signed offset in ms (`clientNow - serverNow`). `null` until a `Date` header is seen. */
  readonly driftMs: number | null;
  /** Whole minutes of absolute drift when skewed, otherwise 0. */
  readonly driftMinutes: number;
}

const INITIAL_SNAPSHOT: ClockSkewSnapshot = {
  skewed: false,
  driftMs: null,
  driftMinutes: 0,
};

const CLOCK_SKEW_EVENT = 'erp:clock-skew-sample';

interface ClockSkewSampleDetail {
  readonly dateHeader: string | null | undefined;
  readonly nowMs: number;
}

interface ClockSkewStore {
  current: ClockSkewSnapshot;
  readonly listeners: Set<() => void>;
}

const CLOCK_SKEW_TOKEN = createRuntimeToken<ClockSkewStore>('erp:clock-skew');

function getClockSkewStore(runtime: AppRuntime): ClockSkewStore {
  return runtime.get(CLOCK_SKEW_TOKEN, () => ({
    current: INITIAL_SNAPSHOT,
    listeners: new Set(),
  }));
}

function emit(store: ClockSkewStore): void {
  for (const listener of store.listeners) listener();
}

export function getClockSkewState(runtime: AppRuntime): ClockSkewSnapshot {
  return getClockSkewStore(runtime).current;
}

export function subscribeClockSkew(listener: () => void, runtime: AppRuntime): () => void {
  const store = getClockSkewStore(runtime);
  store.listeners.add(listener);
  return () => {
    store.listeners.delete(listener);
  };
}

function applyServerDateHeader(
  dateHeader: string | null | undefined,
  nowMs: number,
  runtime: AppRuntime,
): void {
  if (!dateHeader) return;
  const serverMs = Date.parse(dateHeader);
  if (!Number.isFinite(serverMs)) return;
  const store = getClockSkewStore(runtime);
  const driftMs = nowMs - serverMs;
  const absDrift = Math.abs(driftMs);
  const skewed = absDrift >= CLOCK_SKEW_THRESHOLD_MS;
  const driftMinutes = skewed ? Math.max(1, Math.round(absDrift / 60_000)) : 0;
  if (store.current.skewed === skewed && store.current.driftMinutes === driftMinutes) {
    store.current = { ...store.current, driftMs };
    return;
  }
  store.current = { skewed, driftMs, driftMinutes };
  emit(store);
}

/**
 * Computes and stores drift from a standard HTTP `Date` header value on
 * `runtime`, and broadcasts a `CLOCK_SKEW_EVENT` window sample when invoked
 * without an explicit runtime (e.g. from the stateless `http.ts` transport) so
 * isolated mounted `AppRuntime` instances update in sync.
 * Ignores missing or unparseable dates.
 */
export function observeServerDateHeader(
  dateHeader: string | null | undefined,
  nowMs: number = Date.now(),
  runtime?: AppRuntime,
): void {
  if (!dateHeader) return;
  const serverMs = Date.parse(dateHeader);
  if (!Number.isFinite(serverMs)) return;
  applyServerDateHeader(dateHeader, nowMs, runtime ?? currentAppRuntime());
  if (!runtime && typeof window !== 'undefined' && typeof window.dispatchEvent === 'function') {
    window.dispatchEvent(
      new CustomEvent<ClockSkewSampleDetail>(CLOCK_SKEW_EVENT, {
        detail: { dateHeader, nowMs },
      }),
    );
  }
}

/** Subscribes `runtime` to HTTP `Date` samples dispatched by `observeServerDateHeader`. */
export function listenForClockSkewEvents(runtime: AppRuntime): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onSample = (event: Event) => {
    const detail = (event as CustomEvent<ClockSkewSampleDetail>).detail;
    if (!detail) return;
    applyServerDateHeader(detail.dateHeader, detail.nowMs, runtime);
  };
  window.addEventListener(CLOCK_SKEW_EVENT, onSample);
  return () => window.removeEventListener(CLOCK_SKEW_EVENT, onSample);
}

/** Test-only reset for isolated specs. */
export function resetClockSkewForTests(runtime: AppRuntime = currentAppRuntime()): void {
  const store = getClockSkewStore(runtime);
  store.current = INITIAL_SNAPSHOT;
  emit(store);
}
