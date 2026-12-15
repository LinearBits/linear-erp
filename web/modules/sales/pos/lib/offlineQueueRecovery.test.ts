// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { OfflineQueueEntry } from './offlineQueue';

const current = vi.hoisted(() => ({
  accountId: 'account-a',
  selection: { tenantId: 'tenant-a', companyId: 'company-a' },
  call: vi.fn(),
}));

vi.mock('@erp-platform/api/session', () => ({
  currentSessionOwner: () => current.accountId,
  currentSelection: () => current.selection,
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: current.call }));

const QUEUED_AT = '2026-12-03T00:00:00Z';

function entry(overrides: Partial<OfflineQueueEntry> = {}): OfflineQueueEntry {
  return {
    id: 'offline-1',
    kind: 'sale',
    idempotencyKey: 'sale-1',
    registerId: 'register-1',
    sessionId: 'session-1',
    amount: 10,
    currency: 'USD',
    summary: 'Private customer purchase',
    payload: { register_id: 'register-1', session_id: 'session-1', total: 10 },
    createdAt: QUEUED_AT,
    status: 'pending',
    attempts: 1,
    ...overrides,
  };
}

beforeEach(() => {
  vi.resetModules();
  vi.restoreAllMocks();
  vi.stubGlobal('indexedDB', undefined);
  const saved = new Map<string, string>();
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => saved.get(key) ?? null,
    setItem: (key: string, value: string) => {
      saved.set(key, value);
    },
  });
  current.accountId = 'account-a';
  current.selection = { tenantId: 'tenant-a', companyId: 'company-a' };
  current.call.mockReset();
});

describe('POS offline recovery', () => {
  it('replays an interrupted sync using its original transaction key', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry({ status: 'syncing' }));
    expect(queue.unsyncedCount(await queue.listOfflineEntries('register-1'))).toBe(1);
    current.call.mockResolvedValue({ sale_id: 'sale-confirmed', invoice_number: 'INV-1' });
    await expect(queue.syncOfflineEntries('register-1')).resolves.toEqual({
      synced: 1,
      conflicts: 0,
      remaining: 0,
    });
    expect(current.call).toHaveBeenCalledWith(
      'processSaleTransaction',
      expect.objectContaining({ idempotency_key: 'sale-1', queued_at: QUEUED_AT }),
    );
  });

  it('replays a queued return with the time it was made', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(
      entry({ id: 'offline-2', kind: 'return', idempotencyKey: 'return-1', saleId: 'sale-9' }),
    );
    current.call.mockResolvedValue({ return_id: 'ret-1', return_number: 'RET-1' });
    await expect(queue.syncOfflineEntries('register-1')).resolves.toEqual({
      synced: 1,
      conflicts: 0,
      remaining: 0,
    });
    expect(current.call).toHaveBeenCalledWith(
      'processReturn',
      expect.objectContaining({ idempotency_key: 'return-1', queued_at: QUEUED_AT }),
    );
  });

  it('keeps a sale queued when the server does not acknowledge its record', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry());
    current.call.mockResolvedValue(null);
    await expect(queue.syncOfflineEntries('register-1')).resolves.toEqual({
      synced: 0,
      conflicts: 0,
      remaining: 1,
    });
    expect((await queue.listOfflineEntries('register-1'))[0]?.status).toBe('pending');
  });

  it('refuses an offline save when both persistent stores are unavailable', async () => {
    const queue = await import('./offlineQueue');
    vi.spyOn(globalThis.localStorage, 'setItem').mockImplementation(() => {
      throw new Error('Storage quota exceeded');
    });
    await expect(queue.putOfflineEntry(entry())).rejects.toThrow(/save|storage|queue/i);
    expect(await queue.listOfflineEntries('register-1')).toEqual([]);
  });

  it('lists a shared till’s queue to every sign-in of its workspace, never another company', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry());
    // The next cashier or a manager on the same till sees what is still to sync.
    current.accountId = 'account-b';
    expect(await queue.listOfflineEntries('register-1')).toHaveLength(1);
    expect(await queue.listOfflineEntries('register-2')).toEqual([]);
    current.selection = { tenantId: 'tenant-a', companyId: 'company-b' };
    expect(await queue.listOfflineEntries('register-1')).toEqual([]);
    await queue.syncOfflineEntries('register-1');
    expect(current.call).not.toHaveBeenCalled();
    current.selection = { tenantId: 'tenant-b', companyId: 'company-a' };
    expect(await queue.listOfflineEntries('register-1')).toEqual([]);
  });

  it('lets a manager sync another sign-in’s entry under its original key', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry());
    current.accountId = 'manager';
    current.call.mockResolvedValue({ sale_id: 'sale-confirmed', invoice_number: 'INV-1' });
    await expect(queue.syncOfflineEntries('register-1')).resolves.toEqual({
      synced: 1,
      conflicts: 0,
      remaining: 0,
    });
    expect(current.call).toHaveBeenCalledWith(
      'processSaleTransaction',
      expect.objectContaining({ idempotency_key: 'sale-1', queued_at: QUEUED_AT }),
    );
  });

  it('keeps another sign-in’s entry queued when this one may not book it', async () => {
    const { ErpApiError } = await import('@erp-platform/api/http');
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry());
    current.accountId = 'other-cashier';
    current.call.mockRejectedValue(new ErpApiError('not authorized to manage this session', 403));
    await expect(queue.syncOfflineEntries('register-1')).resolves.toEqual({
      synced: 0,
      conflicts: 0,
      remaining: 1,
    });
    const [row] = await queue.listOfflineEntries('register-1');
    expect(row?.status).toBe('pending');
    expect(row?.lastError).toBe(queue.QUEUED_BY_ANOTHER_SIGN_IN);

    // The same refusal of the caller's own entry is final.
    current.accountId = 'account-a';
    await queue.syncOfflineEntries('register-1');
    expect((await queue.listOfflineEntries('register-1'))[0]?.status).toBe('conflict');
  });

  it('stops replay before a second transaction when the active workspace changes', async () => {
    const queue = await import('./offlineQueue');
    await queue.putOfflineEntry(entry());
    await queue.putOfflineEntry(
      entry({ id: 'offline-2', idempotencyKey: 'sale-2', createdAt: '2026-12-03T00:01:00Z' }),
    );
    current.call.mockImplementation(async () => {
      current.selection = { tenantId: 'tenant-b', companyId: 'company-b' };
      return { sale_id: 'sale-confirmed' };
    });
    await queue.syncOfflineEntries('register-1');
    expect(current.call).toHaveBeenCalledTimes(1);
  });

  it('never lists an entry saved without a workspace scope', async () => {
    const queue = await import('./offlineQueue');
    localStorage.setItem('linearbits:pos:offline-queue', JSON.stringify([entry()]));
    expect(await queue.listOfflineEntries('register-1')).toEqual([]);
  });
});
