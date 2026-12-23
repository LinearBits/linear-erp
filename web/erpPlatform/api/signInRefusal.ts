import { useSyncExternalStore } from 'react';

/**
 * A workspace that accepts only some ways of signing in to LinearBits, or asks
 * for a fresh sign-in, answered 403 to the open session. Signing in again is
 * the only way on, so the shell says so once instead of every read failing.
 */
export interface SignInRefusal {
  readonly tenantId: string;
  /** The server's own sentence: what the workspace asks for. */
  readonly message: string;
}

let current: SignInRefusal | null = null;
const listeners = new Set<() => void>();

function set(next: SignInRefusal | null): void {
  current = next;
  for (const listener of [...listeners]) listener();
}

/** Called with every refused ERP answer; keeps the ones that ask for a new sign-in. */
export function noticeSignInRefusal(
  tenantId: string | null,
  status: number,
  message: string,
  details: unknown,
): void {
  if (status !== 403 || !tenantId || !details || typeof details !== 'object') return;
  if (!('sign_in_again' in details)) return;
  if (current?.tenantId === tenantId && current.message === message) return;
  set({ tenantId, message });
}

export function clearSignInRefusal(): void {
  if (current) set(null);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** The refusal of the workspace `tenantId`, or null. */
export function useSignInRefusal(tenantId: string | null): SignInRefusal | null {
  const refusal = useSyncExternalStore(subscribe, () => current);
  return refusal && refusal.tenantId === tenantId ? refusal : null;
}
