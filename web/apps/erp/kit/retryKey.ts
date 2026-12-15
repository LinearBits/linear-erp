/**
 * The Idempotency-Key for a write the user may send again. A resend of the
 * same request after an unknown outcome (the network dropped, the server
 * failed or still runs the first attempt) reuses the key, so the server
 * answers with the first result instead of writing twice. A changed request,
 * a success, or an answer the server keeps for the key (a 400 or 422) starts
 * a fresh one, so a corrected resend is not refused as a reused key.
 */
export interface RetryKey {
  keyFor(signature: string): string;
  settle(error?: unknown): void;
  reset(): void;
}

/** Statuses the server's idempotency store does not keep: the write did not finish. */
const UNSETTLED = new Set([401, 403, 408, 409, 423, 425, 429, 499]);

function newKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `erp-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/** Whether the server answered `error` for good (and keeps that answer under its key). */
export function isSettledFailure(error: unknown): boolean {
  const status = (error as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status >= 400 && status < 500 && !UNSETTLED.has(status);
}

export function createRetryKey(): RetryKey {
  let held: { signature: string; key: string } | null = null;
  return {
    keyFor(signature) {
      if (held?.signature !== signature) held = { signature, key: newKey() };
      return held.key;
    },
    settle(error) {
      if (error === undefined || isSettledFailure(error)) held = null;
    },
    reset() {
      held = null;
    },
  };
}
