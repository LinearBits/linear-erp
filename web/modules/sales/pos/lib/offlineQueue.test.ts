import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { ErpApiError } from '@erp-platform/api/http';
import * as erpClient from '@erp-platform/api/client';
import {
  connectErpWorkspace,
  connectPosTerminalSession,
  resetErpSessionForTests,
} from '@erp-platform/api/session';
import {
  isLikelyOfflineError,
  listOfflineEntries,
  putOfflineEntry,
  removeOfflineEntry,
  requeueOfflineSale,
  syncOfflineEntries,
  syncSummary,
  unsyncedCount,
  type OfflineQueueEntry,
} from './offlineQueue';

describe('POS offline queue', () => {
  beforeEach(async () => {
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 'tenant-1', companyId: 'company-1' }, 'account-1');
    const existing = await listOfflineEntries();
    for (const row of existing) await removeOfflineEntry(row.id);
    vi.restoreAllMocks();
  });

  it('detects network / gateway offline failures vs business 4xx refusals', () => {
    expect(isLikelyOfflineError(new ErpApiError('Gateway', 503))).toBe(true);
    expect(isLikelyOfflineError(new TypeError('Failed to fetch'))).toBe(true);
    expect(isLikelyOfflineError(new ErpApiError('Stock changed', 409))).toBe(false);
  });

  it('never takes a company rule that could not run for a lost connection', () => {
    const details = { rule: 'custom.age_check', rule_title: 'Age check' };
    expect(
      isLikelyOfflineError(new ErpApiError('The rule could not check this', 503, '', details)),
    ).toBe(false);
  });

  it('persists entries, replays them on sync, and marks 4xx refusals as conflicts', async () => {
    const sale: OfflineQueueEntry = {
      id: 'off-1',
      kind: 'sale',
      idempotencyKey: 'sale-key-1',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 42.5,
      currency: 'USD',
      summary: '2 items · Walk-in',
      payload: { register_id: 'reg-1', total: 42.5 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 1,
    };
    const conflictSale: OfflineQueueEntry = {
      ...sale,
      id: 'off-2',
      idempotencyKey: 'sale-key-2',
      createdAt: '2026-11-29T06:01:00Z',
    };

    await putOfflineEntry(sale);
    await putOfflineEntry(conflictSale);

    const callSpy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ sale_id: 's-1', invoice_number: 'INV-100' })
      .mockRejectedValueOnce(new ErpApiError('Price changed since offline sale', 409));

    const result = await syncOfflineEntries('reg-1');
    expect(callSpy).toHaveBeenCalledTimes(2);
    expect(result).toEqual({ synced: 1, conflicts: 1, remaining: 0 });

    const after = await listOfflineEntries('reg-1');
    const syncedRow = after.find((e) => e.id === 'off-1');
    const conflictRow = after.find((e) => e.id === 'off-2');
    expect(syncedRow?.status).toBe('synced');
    expect(syncedRow?.syncedNumber).toBe('INV-100');
    expect(conflictRow?.status).toBe('conflict');
    expect(conflictRow?.lastError).toContain('Price changed');
  });

  it('settles a hospitality sale against its booked id, and tries again after a dropped settle', async () => {
    await putOfflineEntry({
      id: 'off-k',
      kind: 'sale',
      idempotencyKey: 'sale-key-k',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 30,
      currency: 'USD',
      summary: '2 items · Table 4',
      payload: { register_id: 'reg-1', total: 30 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 1,
      kitchen: { ticketIds: ['kt-1'], tableLayoutId: 'tbl-4', tableLabel: 'Table 4' },
    });
    const callSpy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ sale_id: 's-9', invoice_number: 'INV-9' })
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValueOnce({ settled_count: 1, ticket_ids: ['kt-1'] });

    const first = await syncOfflineEntries('reg-1');
    expect(first).toEqual({ synced: 1, conflicts: 0, remaining: 0, kitchenOpen: 1 });
    // Only the order's own tickets: by now its table may seat the next party.
    expect(callSpy.mock.calls[1]).toEqual([
      'settleKitchenTickets',
      { sale_id: 's-9', ticket_ids: ['kt-1'] },
    ]);
    expect(unsyncedCount(await listOfflineEntries('reg-1'))).toBe(1);
    expect((await listOfflineEntries('reg-1'))[0]?.kitchen?.closed).toBeUndefined();

    const second = await syncOfflineEntries('reg-1');
    expect(second).toEqual({ synced: 0, conflicts: 0, remaining: 0, kitchenClosed: 1 });
    expect(syncSummary(second)).toEqual({
      message: 'Closed the kitchen tickets of 1 booked sale',
      tone: 'success',
    });
    expect(callSpy).toHaveBeenCalledTimes(3);
    expect(unsyncedCount(await listOfflineEntries('reg-1'))).toBe(0);
    expect((await listOfflineEntries('reg-1'))[0]?.kitchen?.closed).toBe(true);

    await syncOfflineEntries('reg-1');
    expect(callSpy).toHaveBeenCalledTimes(3);
  });

  it('stops retrying a settle the server refuses, and says the tickets are still open', async () => {
    await putOfflineEntry({
      id: 'off-r',
      kind: 'sale',
      idempotencyKey: 'sale-key-r',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 12,
      currency: 'USD',
      summary: '1 item · Table 2',
      payload: { register_id: 'reg-1', total: 12 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 1,
      kitchen: { ticketIds: ['kt-2'] },
    });
    const callSpy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ sale_id: 's-3', invoice_number: 'INV-3' })
      .mockRejectedValueOnce(new ErpApiError('Ticket is voided', 409));

    const result = await syncOfflineEntries('reg-1');
    expect(result).toEqual({ synced: 1, conflicts: 0, remaining: 0, kitchenRefused: 1 });
    expect(syncSummary(result)).toEqual({
      message:
        'Synced 1 offline transaction; the kitchen tickets of 1 booked sale could not be closed from here: mark them served on the kitchen display',
      tone: 'warn',
    });
    await syncOfflineEntries('reg-1');
    expect(callSpy).toHaveBeenCalledTimes(2);
  });

  it('keeps a paid sale queued when the sign-in lapsed while offline', async () => {
    await putOfflineEntry({
      id: 'off-401',
      kind: 'sale',
      idempotencyKey: 'sale-key-401',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 12,
      currency: 'USD',
      summary: '1 item · Walk-in',
      payload: { register_id: 'reg-1', total: 12 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 1,
    });
    vi.spyOn(erpClient, 'callErpFunction').mockRejectedValueOnce(
      new ErpApiError('Sign in again', 401),
    );
    expect(await syncOfflineEntries('reg-1')).toEqual({ synced: 0, conflicts: 0, remaining: 1 });
    const [row] = await listOfflineEntries('reg-1');
    expect(row?.status).toBe('pending');
    expect(row?.lastError).toContain('Sign in again');
  });

  it('sends a refused sale again under its own idempotency key', async () => {
    const refused: OfflineQueueEntry = {
      id: 'off-again',
      kind: 'sale',
      idempotencyKey: 'sale-key-again',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 30,
      currency: 'USD',
      summary: '1 item · Walk-in',
      payload: { register_id: 'reg-1', total: 30 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'conflict',
      attempts: 1,
      lastError: 'Not enough stock',
    };
    await putOfflineEntry(refused);
    await putOfflineEntry({ ...refused, id: 'off-return', kind: 'return' });
    await expect(requeueOfflineSale('off-return')).rejects.toThrow('Only a refused sale');

    await requeueOfflineSale('off-again');
    const callSpy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ sale_id: 's-9', invoice_number: 'INV-9' });
    expect(await syncOfflineEntries('reg-1')).toEqual({ synced: 1, conflicts: 0, remaining: 0 });
    expect(callSpy).toHaveBeenCalledWith(
      'processSaleTransaction',
      expect.objectContaining({ idempotency_key: 'sale-key-again', queued_at: refused.createdAt }),
    );
    const rows = await listOfflineEntries('reg-1');
    expect(rows.find((e) => e.id === 'off-again')?.status).toBe('synced');
    expect(rows.find((e) => e.id === 'off-return')?.status).toBe('conflict');
    await expect(requeueOfflineSale('off-again')).rejects.toThrow('Only a refused sale');
  });

  it('closes a table order that fired nothing without asking the kitchen', async () => {
    await putOfflineEntry({
      id: 'off-t',
      kind: 'sale',
      idempotencyKey: 'sale-key-t',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 8,
      currency: 'USD',
      summary: '1 item · Table 6',
      payload: { register_id: 'reg-1', total: 8 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 1,
      kitchen: { tableLayoutId: 'tbl-6', tableLabel: 'Table 6' },
    });
    const callSpy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ sale_id: 's-6', invoice_number: 'INV-6' });
    expect(await syncOfflineEntries('reg-1')).toEqual({ synced: 1, conflicts: 0, remaining: 0 });
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect((await listOfflineEntries('reg-1'))[0]?.kitchen?.closed).toBe(true);
  });

  it('reports a sync as a success only when nothing was refused or left queued', () => {
    expect(syncSummary({ synced: 2, conflicts: 0, remaining: 0 })).toEqual({
      message: 'Synced 2 offline transactions',
      tone: 'success',
    });
    expect(syncSummary({ synced: 1, conflicts: 1, remaining: 0 })).toEqual({
      message: 'Synced 1 offline transaction; 1 transaction needs supervisor resolution',
      tone: 'warn',
    });
    expect(syncSummary({ synced: 0, conflicts: 0, remaining: 3 })).toEqual({
      message: '3 transactions did not sync and stay queued',
      tone: 'warn',
    });
    expect(syncSummary({ synced: 0, conflicts: 0, remaining: 0 })).toEqual({
      message: 'Every offline sale is sent',
      tone: 'info',
    });
  });

  it('counts the entries still to reach the server', () => {
    const entry = (status: OfflineQueueEntry['status']) => ({ status }) as OfflineQueueEntry;
    expect(
      unsyncedCount([
        entry('pending'),
        entry('conflict'),
        entry('synced'),
        entry('discarded'),
        entry('syncing'),
      ]),
    ).toBe(3);
    expect(unsyncedCount([])).toBe(0);
  });

  it('coalesces concurrent syncOfflineEntries calls for the same register scope', async () => {
    await putOfflineEntry({
      id: 'off-concurrent',
      kind: 'sale',
      idempotencyKey: 'sale-key-concurrent',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 19.5,
      currency: 'USD',
      summary: '1 item · Walk-in',
      payload: { register_id: 'reg-1', total: 19.5 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 0,
    });
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const callSpy = vi.spyOn(erpClient, 'callErpFunction').mockImplementation(async () => {
      await gate;
      return { sale_id: 's-conc', invoice_number: 'INV-CONC' };
    });

    const runtime = createAppRuntime();
    const p1 = syncOfflineEntries('reg-1', runtime);
    const p2 = syncOfflineEntries('reg-1', runtime);
    expect(p2).toBe(p1);
    release();
    const [r1, r2] = await Promise.all([p1, p2]);
    expect(r1).toEqual({ synced: 1, conflicts: 0, remaining: 0 });
    expect(r2).toEqual(r1);
    expect(callSpy).toHaveBeenCalledTimes(1);
  });

  it('does not overwrite an entry already marked synced by another worker when a late error occurs', async () => {
    const original: OfflineQueueEntry = {
      id: 'off-race',
      kind: 'sale',
      idempotencyKey: 'sale-key-race',
      registerId: 'reg-1',
      sessionId: 'sess-1',
      amount: 25,
      currency: 'USD',
      summary: '1 item · Walk-in',
      payload: { register_id: 'reg-1', total: 25 },
      createdAt: '2026-11-29T06:00:00Z',
      status: 'pending',
      attempts: 0,
    };
    await putOfflineEntry(original);

    vi.spyOn(erpClient, 'callErpFunction').mockImplementationOnce(async () => {
      // Simulate another tab persisting the entry as synced before this request fails.
      await putOfflineEntry({
        ...original,
        status: 'synced',
        syncedRecordId: 's-already',
        syncedNumber: 'INV-ALREADY',
      });
      throw new ErpApiError('Duplicate request rejected', 409);
    });

    const res = await syncOfflineEntries('reg-1');
    expect(res).toEqual({ synced: 1, conflicts: 0, remaining: 0 });
    const [row] = await listOfflineEntries('reg-1');
    expect(row?.status).toBe('synced');
    expect(row?.syncedRecordId).toBe('s-already');
  });

  it('closes IDBDatabase handles in finally even when IndexedDB transactions fail', async () => {
    const closeSpy = vi.fn();
    const fakeDb = {
      transaction: () => {
        throw new Error('tx boom');
      },
      close: closeSpy,
    } as unknown as IDBDatabase;
    const origIdb = globalThis.indexedDB;
    vi.stubGlobal('indexedDB', {
      open: () => {
        const req: { result?: IDBDatabase; onsuccess?: () => void; onerror?: () => void } = {};
        queueMicrotask(() => {
          req.result = fakeDb;
          req.onsuccess?.();
        });
        return req;
      },
    });
    try {
      await listOfflineEntries('reg-1');
      await removeOfflineEntry('non-existent');
      expect(closeSpy).toHaveBeenCalledTimes(2);
    } finally {
      vi.stubGlobal('indexedDB', origIdb);
    }
  });

  it('keeps Cashier A queued sale pending when Cashier B receives 403 on a shared terminal', async () => {
    connectPosTerminalSession(
      { tenantId: 'tenant-1', companyId: 'company-1' },
      'tok-a',
      'cashier-a',
    );
    await putOfflineEntry({
      id: 'off-cashier-a',
      kind: 'sale',
      idempotencyKey: 'key-a',
      registerId: 'reg-1',
      sessionId: 'sess-a',
      amount: 25,
      currency: 'USD',
      summary: '1 item · Walk-in',
      payload: { register_id: 'reg-1', total: 25 },
      createdAt: '2026-12-21T12:00:00Z',
      status: 'pending',
      attempts: 1,
    });

    connectPosTerminalSession(
      { tenantId: 'tenant-1', companyId: 'company-1' },
      'tok-b',
      'cashier-b',
    );
    vi.spyOn(erpClient, 'callErpFunction').mockRejectedValueOnce(new ErpApiError('Forbidden', 403));

    const result = await syncOfflineEntries('reg-1');
    expect(result.conflicts).toBe(0);
    expect(result.remaining).toBe(1);
    const [row] = await listOfflineEntries('reg-1');
    expect(row?.status).toBe('pending');
  });
});
