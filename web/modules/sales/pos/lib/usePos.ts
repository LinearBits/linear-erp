import { useRef, useState } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import type { EntityListParams } from '@erp-platform/api/client';
import { keptRead } from '@erp-platform/api/terminalReads';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { newIdempotencyKey } from './checkout';
import { loadPages } from './loadPages';

/** Every row of a list, read a page at a time: a store past one page still sees them all. */
async function readAll(
  entity: string,
  params: Omit<EntityListParams, 'page' | 'size' | 'signal'>,
  signal: AbortSignal,
): Promise<{ readonly items: readonly ErpRecord[]; readonly total: number }> {
  const { rows, total } = await loadPages(entity, params, signal);
  return { items: rows, total };
}

const TILL_FIELDS = [
  'id',
  'session_number',
  'register_id',
  'register_name',
  'cashier_id',
  'cashier_name',
  'opened_at',
  'opening_balance',
  'total_sales',
  'total_transactions',
  'status',
];

/** Every open cashier session the viewer may read, newest first. */
export function useOpenTills() {
  return useErpResource('entity:CashierSession:pos-open', (signal) =>
    keptRead('open-tills', () =>
      readAll(
        'CashierSession',
        { filter: { status: 'open' }, sort: '-opened_at', fields: TILL_FIELDS },
        signal,
      ),
    ),
  );
}

/** Active registers, by name. */
export function useRegisters() {
  return useErpResource('entity:Register:pos-active', (signal) =>
    readAll(
      'Register',
      {
        filter: { is_active: true },
        sort: 'name',
        fields: ['id', 'name', 'register_number', 'status', 'opening_balance'],
      },
      signal,
    ),
  );
}

/** Session, register, and drawer reads go stale together after any till write. */
export function invalidateTills(): void {
  invalidateErpResources('entity:CashierSession:');
  invalidateErpResources('entity:Register:');
  invalidateErpResources('entity:CashMovement:');
  invalidateErpResources('pos:till-summary:');
  invalidateErpResources('pos:shift-report:');
}

/**
 * A read's failure, held while the read runs again: on a polled screen the
 * error and its retry stay put until a reload succeeds, instead of vanishing
 * and coming back (taking focus and re-announcing) on every poll.
 */
export function useHeldError(read: {
  readonly error: string | null;
  readonly loading: boolean;
}): string | null {
  const settled = read.error !== null || !read.loading;
  const [held, setHeld] = useState<string | null>(read.error);
  if (settled && held !== read.error) setHeld(read.error);
  return settled ? read.error : held;
}

/**
 * One idempotency key per distinct request: a retry of the same request
 * (after a timeout) reuses it, so the server answers with the first result
 * instead of booking twice; a changed request gets a new key. `done` forgets
 * it once the request succeeded, so an identical next request is a new one.
 */
export function useAttemptKey(prefix: string) {
  const attempt = useRef<{ signature: string; key: string } | null>(null);
  return {
    keyFor: (signature: string) => {
      if (attempt.current?.signature !== signature) {
        attempt.current = { signature, key: newIdempotencyKey(prefix) };
      }
      return attempt.current.key;
    },
    done: () => {
      attempt.current = null;
    },
  };
}
