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

let current: ClockSkewSnapshot = INITIAL_SNAPSHOT;
const listeners = new Set<() => void>();

function emit(): void {
  for (const listener of listeners) listener();
}

export function getClockSkewState(): ClockSkewSnapshot {
  return current;
}

export function subscribeClockSkew(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/**
 * Computes and stores drift from a standard HTTP `Date` header value.
 * Ignores missing or unparseable dates.
 */
export function observeServerDateHeader(
  dateHeader: string | null | undefined,
  nowMs: number = Date.now(),
): void {
  if (!dateHeader) return;
  const serverMs = Date.parse(dateHeader);
  if (!Number.isFinite(serverMs)) return;
  const driftMs = nowMs - serverMs;
  const absDrift = Math.abs(driftMs);
  const skewed = absDrift >= CLOCK_SKEW_THRESHOLD_MS;
  const driftMinutes = skewed ? Math.max(1, Math.round(absDrift / 60_000)) : 0;
  if (current.skewed === skewed && current.driftMinutes === driftMinutes) {
    current = { ...current, driftMs };
    return;
  }
  current = { skewed, driftMs, driftMinutes };
  emit();
}

/** Test-only reset for isolated specs. */
export function resetClockSkewForTests(): void {
  current = INITIAL_SNAPSHOT;
  emit();
}
