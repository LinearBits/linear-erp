import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { ruleBehind } from '@erp-platform/api/ruleRefusal';
import { settleKitchenTickets } from './posHospitalityApi';
import {
  captureOfflineQueueScope,
  listOfflineEntries,
  putOfflineEntry,
  readAllOfflineEntries,
  scopeIsCurrent,
  type OfflineQueueEntry,
  type OfflineQueueScope,
} from './offlineQueueStorage';
import { confirmedTransactionId } from './transactionResult';

/**
 * Durable POS offline transaction queue replay & conflict policy. Storage
 * lives in `offlineQueueStorage.ts`.
 *
 * A till is shared: the queue is listed per workspace (tenant and company)
 * and register, whoever signed in when an entry was saved, so the next
 * cashier or a manager sees what is still to sync before closing the till.
 * Another workspace's entries are never listed or replayed.
 */

export {
  captureOfflineQueueScope,
  listOfflineEntries,
  putOfflineEntry,
  removeOfflineEntry,
  scopeIsCurrent,
  type OfflineQueueEntry,
  type OfflineQueueScope,
} from './offlineQueueStorage';

/**
 * Puts a refused sale back in line. It is sent again with its original
 * idempotency key, so it books at most once; the server checks it afresh, and
 * a refusal that still stands brings it back as a conflict.
 */
export async function requeueOfflineSale(id: string): Promise<OfflineQueueEntry> {
  const current = (await listOfflineEntries()).find((e) => e.id === id);
  if (!current || current.kind !== 'sale' || current.status !== 'conflict')
    throw new Error('Only a refused sale can be sent again.');
  return putOfflineEntry({ ...current, status: 'pending' });
}

/** A booked sale whose kitchen tickets are still to be closed: the next sync tries again. */
export function kitchenStillOpen(entry: OfflineQueueEntry): boolean {
  return (
    entry.kind === 'sale' && entry.status === 'synced' && !!entry.kitchen && !entry.kitchen.closed
  );
}

/** Entries a sync still has work for: waiting to sync, or booked with kitchen tickets to close. */
export function syncableCount(entries: readonly OfflineQueueEntry[]): number {
  return entries.filter(
    (e) => e.status === 'pending' || e.status === 'syncing' || kitchenStillOpen(e),
  ).length;
}

/**
 * Whether a refund of the sale waits in the queue (to sync, or as a conflict): the
 * server does not know of it yet, so the till refunds nothing more of that sale.
 */
export function saleHasWaitingReturn(
  entries: readonly OfflineQueueEntry[],
  saleId: string,
): boolean {
  return entries.some(
    (e) =>
      e.kind === 'return' &&
      e.saleId === saleId &&
      (e.status === 'pending' || e.status === 'syncing' || e.status === 'conflict'),
  );
}

/** Entries with work left for the server: syncable, or held as a conflict. */
export function unsyncedCount(entries: readonly OfflineQueueEntry[]): number {
  return syncableCount(entries) + entries.filter((e) => e.status === 'conflict').length;
}

export function isLikelyOfflineError(err: unknown): boolean {
  if (typeof navigator !== 'undefined' && navigator.onLine === false) return true;
  if (err instanceof ErpApiError) {
    // A company's rule that could not run answers 503 as well, but it did answer: no.
    if (ruleBehind(err.details)) return false;
    return (
      err.status === 0 ||
      err.status === 408 ||
      err.status === 502 ||
      err.status === 503 ||
      err.status === 504
    );
  }
  if (err instanceof TypeError) return true;
  return false;
}

/**
 * A refusal the same request will always get. A 401 is not one: the sign-in
 * lapsed while the till was offline, and a sale the customer already paid
 * for must wait for the cashier to sign in again, not become a conflict that
 * can only be discarded.
 */
function isPermanentRefusal(err: unknown): boolean {
  return (
    err instanceof ErpApiError &&
    err.status >= 400 &&
    err.status < 500 &&
    err.status !== 401 &&
    err.status !== 408 &&
    err.status !== 429
  );
}

/**
 * The server refused to book another sign-in's entry for this caller: only
 * the session's cashier or a POS admin rings on a session. The entry stays
 * queued for one of them instead of becoming a conflict.
 */
function refusedForThisSignIn(
  entry: OfflineQueueEntry,
  scope: OfflineQueueScope,
  err: unknown,
): boolean {
  return (
    entry.scope?.accountId !== scope.accountId && err instanceof ErpApiError && err.status === 403
  );
}

/** Why another sign-in's entry stays queued after this one was refused it. */
export const QUEUED_BY_ANOTHER_SIGN_IN =
  'Saved by another sign-in on this till: its cashier or a manager syncs it.';

interface OfflineSyncResult {
  readonly synced: number;
  readonly conflicts: number;
  readonly remaining: number;
  /** Booked sales whose kitchen tickets were closed in this run. */
  readonly kitchenClosed?: number | undefined;
  /** Booked sales whose kitchen tickets the next sync tries to close again. */
  readonly kitchenOpen?: number | undefined;
  /** Booked sales whose kitchen tickets the server refused to close: the kitchen bumps them. */
  readonly kitchenRefused?: number | undefined;
}

type KitchenOutcome = 'none' | 'closed' | 'retry' | 'refused';

/**
 * Links a booked offline sale's kitchen tickets to it. Only the tickets the
 * order fired are named: by the time a queued sale syncs, its table may seat
 * the next party, whose tickets a sweep of the table would take with it. A
 * dropped connection leaves the settle for the next sync; a refusal is final.
 */
async function settleOfflineKitchen(
  entry: OfflineQueueEntry,
  scope: OfflineQueueScope,
): Promise<KitchenOutcome> {
  const { kitchen, syncedRecordId } = entry;
  if (!kitchenStillOpen(entry) || !kitchen || !syncedRecordId) return 'none';
  const ticketIds = kitchen.ticketIds ?? [];
  let outcome: KitchenOutcome = ticketIds.length > 0 ? 'closed' : 'none';
  if (ticketIds.length > 0) {
    try {
      await settleKitchenTickets({ ticketIds, saleId: syncedRecordId });
    } catch (err) {
      if (!isPermanentRefusal(err) || refusedForThisSignIn(entry, scope, err)) return 'retry';
      outcome = 'refused';
    }
  }
  await putOfflineEntry({ ...entry, kitchen: { ...kitchen, closed: true } });
  return outcome;
}

const IN_FLIGHT_SYNCS_TOKEN = createRuntimeToken<Map<string, Promise<OfflineSyncResult>>>(
  'erp:pos-offline-in-flight-syncs',
);
const syncScopeKey = (scope: OfflineQueueScope, registerId?: string): string =>
  `${scope.accountId}|${scope.tenantId}|${scope.companyId}|${registerId ?? '*'}`;
const latestEntryById = async (id: string): Promise<OfflineQueueEntry | undefined> =>
  (await readAllOfflineEntries()).find((row) => row.id === id);

/** Replays every pending offline entry for a register using its original idempotency key. */
export function syncOfflineEntries(
  registerId?: string,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<OfflineSyncResult> {
  const scope = captureOfflineQueueScope();
  const inFlight = runtime.get(IN_FLIGHT_SYNCS_TOKEN, () => new Map());
  const key = syncScopeKey(scope, registerId);
  const existing =
    inFlight.get(key) ??
    (registerId !== undefined ? inFlight.get(syncScopeKey(scope, undefined)) : undefined);
  if (existing) return existing;
  const run = runSyncOfflineEntries(scope, registerId).finally(() => {
    if (inFlight.get(key) === run) inFlight.delete(key);
  });
  inFlight.set(key, run);
  return run;
}

async function runSyncOfflineEntries(
  scope: OfflineQueueScope,
  registerId?: string,
): Promise<OfflineSyncResult> {
  const entries = await listOfflineEntries(registerId);
  const actionable = entries
    .filter((e) => e.status === 'pending' || e.status === 'syncing')
    .reverse();
  let synced = 0;
  let conflicts = 0;
  let remaining = 0;
  const booked = entries.filter(kitchenStillOpen);

  for (const entry of actionable) {
    if (!scopeIsCurrent(scope)) {
      remaining += 1;
      continue;
    }
    const beforeSync = await latestEntryById(entry.id);
    if (beforeSync?.status === 'synced' || beforeSync?.status === 'discarded') {
      if (beforeSync.status === 'synced') {
        synced += 1;
        if (kitchenStillOpen(beforeSync)) booked.push(beforeSync);
      }
      continue;
    }
    const base = beforeSync ?? entry;
    const syncingEntry = await putOfflineEntry({
      ...base,
      status: 'syncing',
      attempts: base.attempts + 1,
    });
    if (!scopeIsCurrent(scope)) {
      remaining += 1;
      continue;
    }
    try {
      const fnName = base.kind === 'sale' ? 'processSaleTransaction' : 'processReturn';
      // queued_at lets a sale or return rung while the session was open still
      // book on it after a manager force-closed the session (late), and
      // measures a return's window to when it was made.
      const res = await callErpFunction<Record<string, unknown> | null>(fnName, {
        ...base.payload,
        queued_at: base.createdAt,
        idempotency_key: base.idempotencyKey,
      });
      const recordId = confirmedTransactionId(res, base.kind);
      const saved = await putOfflineEntry({
        ...syncingEntry,
        status: 'synced',
        attempts: base.attempts + 1,
        lastError: undefined,
        syncedRecordId: recordId,
        syncedNumber: String(res?.['invoice_number'] ?? res?.['return_number'] ?? ''),
      });
      synced += 1;
      if (saved.kitchen) booked.push(saved);
    } catch (err) {
      // Another tab or concurrent worker may have already marked this entry synced
      // (or discarded it) while our request was in flight; never clobber it.
      const latest = await latestEntryById(entry.id);
      if (latest?.status === 'synced' || latest?.status === 'discarded') {
        if (latest.status === 'synced') {
          synced += 1;
          if (kitchenStillOpen(latest)) booked.push(latest);
        }
        continue;
      }
      const target = latest ?? syncingEntry;
      const notOurs = refusedForThisSignIn(base, scope, err);
      const msg = notOurs
        ? QUEUED_BY_ANOTHER_SIGN_IN
        : err instanceof Error && err.message
          ? err.message
          : 'Sync failed.';
      if (isPermanentRefusal(err) && !notOurs) {
        conflicts += 1;
        await putOfflineEntry({
          ...target,
          status: 'conflict',
          attempts: base.attempts + 1,
          lastError: msg,
        });
      } else {
        remaining += 1;
        await putOfflineEntry({
          ...target,
          status: 'pending',
          attempts: base.attempts + 1,
          lastError: msg,
        });
      }
    }
  }

  const kitchen = { closed: 0, retry: 0, refused: 0, none: 0 };
  for (const entry of booked) {
    kitchen[scopeIsCurrent(scope) ? await settleOfflineKitchen(entry, scope) : 'retry'] += 1;
  }

  return {
    synced,
    conflicts,
    remaining,
    ...(kitchen.closed > 0 ? { kitchenClosed: kitchen.closed } : {}),
    ...(kitchen.retry > 0 ? { kitchenOpen: kitchen.retry } : {}),
    ...(kitchen.refused > 0 ? { kitchenRefused: kitchen.refused } : {}),
  };
}

/** What a sync run tells the cashier: every outcome, and success only when nothing was left behind. */
export function syncSummary(result: OfflineSyncResult): {
  readonly message: string;
  readonly tone: 'success' | 'warn' | 'info';
} {
  const { synced, conflicts, remaining, kitchenClosed = 0, kitchenOpen = 0 } = result;
  const { kitchenRefused = 0 } = result;
  const parts = [
    synced > 0 ? `Synced ${countOf(synced, 'offline transaction')}` : '',
    conflicts > 0
      ? `${countOf(conflicts, 'transaction')} ${conflicts === 1 ? 'needs' : 'need'} supervisor resolution`
      : '',
    remaining > 0
      ? `${countOf(remaining, 'transaction')} did not sync and ${remaining === 1 ? 'stays' : 'stay'} queued`
      : '',
    synced === 0 && kitchenClosed > 0
      ? `closed the kitchen tickets of ${countOf(kitchenClosed, 'booked sale')}`
      : '',
    kitchenOpen > 0
      ? `kitchen tickets for ${countOf(kitchenOpen, 'booked sale')} are still open: sync again, or mark them served on the kitchen display`
      : '',
    kitchenRefused > 0
      ? `the kitchen tickets of ${countOf(kitchenRefused, 'booked sale')} could not be closed from here: mark them served on the kitchen display`
      : '',
  ].filter(Boolean);
  if (parts.length === 0) return { message: 'Every offline sale is sent', tone: 'info' };
  const message = parts.join('; ');
  return {
    message: message.charAt(0).toUpperCase() + message.slice(1),
    tone:
      conflicts > 0 || remaining > 0 || kitchenOpen > 0 || kitchenRefused > 0 ? 'warn' : 'success',
  };
}
