import { useRef } from 'react';

/** A fresh idempotency key: `crypto.randomUUID` exists only in secure contexts. */
function freshKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `finance-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/**
 * The idempotency key of one write. Sending the same details again (a retry
 * after an answer was lost) reuses the key, so the server applies them once;
 * other details, or the same ones after `settled`, get a new key.
 */
export function useRetryKey() {
  const attempt = useRef<{ readonly details: string; readonly key: string } | null>(null);
  const keyFor = (details: unknown): string => {
    const text = JSON.stringify(details);
    if (attempt.current?.details !== text) attempt.current = { details: text, key: freshKey() };
    return attempt.current.key;
  };
  const settled = () => {
    attempt.current = null;
  };
  return { keyFor, settled } as const;
}
