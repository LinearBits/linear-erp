// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { OfflineQueueEntry } from '../lib/offlineQueue';
import { OfflineQueueSheet } from './OfflineQueueSheet';

const queue = vi.hoisted(() => ({
  entries: [] as OfflineQueueEntry[],
  discardOfflineSale: vi.fn(async () => ({ success: true, status: 'discarded' })),
  resolveOfflineReturn: vi.fn(async () => ({
    success: true,
    action: 'retry',
    status: 'retry_approved',
  })),
  sync: vi.fn(async () => ({ synced: 0, conflicts: 0, remaining: 0 })),
  requeue: vi.fn(async () => undefined),
}));

vi.mock('../lib/offlineQueue', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/offlineQueue')>()),
  listOfflineEntries: vi.fn(async () => queue.entries),
  putOfflineEntry: vi.fn(async () => undefined),
  syncOfflineEntries: queue.sync,
  requeueOfflineSale: queue.requeue,
}));
vi.mock('../lib/posResolutionApi', () => ({
  discardOfflineSale: queue.discardOfflineSale,
  resolveOfflineReturn: queue.resolveOfflineReturn,
}));
vi.mock('./ManagerApproval', () => ({
  ManagerApproval: ({
    need,
    onApproved,
  }: {
    need: { action: string; resourceId: string; amount: number };
    onApproved: (token: string) => void;
  }) => (
    <button tabIndex={0} type="button" onClick={() => onApproved('manager-token')}>
      {`Manager: ${need.action} ${need.resourceId} ${need.amount}`}
    </button>
  ),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(() => {
  cleanup();
  queue.discardOfflineSale.mockClear();
  queue.resolveOfflineReturn.mockClear();
  queue.sync.mockClear();
  queue.requeue.mockClear();
});

const session = { id: 'sess-1', register_id: 'reg-1' };

function conflict(kind: OfflineQueueEntry['kind']): OfflineQueueEntry {
  return {
    id: `entry-${kind}`,
    kind,
    idempotencyKey: `key-${kind}`,
    registerId: 'reg-1',
    sessionId: 'sess-1',
    amount: 20,
    currency: 'USD',
    summary: kind === 'sale' ? 'Mug ×2' : 'Return of Mug',
    payload: {},
    createdAt: '2026-11-18T10:00:00Z',
    status: 'conflict',
    attempts: 2,
  };
}

async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

async function openResolution(kind: OfflineQueueEntry['kind'], onClose = vi.fn()) {
  queue.entries = [conflict(kind)];
  render(<OfflineQueueSheet session={session} onClose={onClose} />);
  await settle();
  fireEvent.click(screen.getByRole('button', { name: 'Resolve conflict' }));
  return screen.getByRole('textbox', { name: 'Audit reason' });
}

describe('OfflineQueueSheet list', () => {
  it('shows a sale that synced in the background while the sheet was open', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    try {
      queue.entries = [{ ...conflict('sale'), status: 'pending' }];
      render(<OfflineQueueSheet session={session} onClose={vi.fn()} />);
      await settle();
      expect(screen.getByText('Waiting')).toBeTruthy();
      queue.entries = [{ ...conflict('sale'), status: 'synced' }];
      act(() => void vi.advanceTimersByTime(2_000));
      await settle();
      expect(screen.getByText('Sent')).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('OfflineQueueSheet resolution', () => {
  it('sends a refused sale again without discarding it; a return still needs a supervisor', async () => {
    queue.entries = [conflict('sale'), conflict('return')];
    render(<OfflineQueueSheet session={session} onClose={vi.fn()} />);
    await settle();
    const sendAgain = screen.getAllByRole('button', { name: 'Send again' });
    expect(sendAgain).toHaveLength(1);
    fireEvent.click(sendAgain[0] as HTMLElement);
    await settle();
    expect(queue.requeue).toHaveBeenCalledWith('entry-sale');
    expect(queue.sync).toHaveBeenCalledTimes(1);
    expect(queue.discardOfflineSale).not.toHaveBeenCalled();
  });

  it('puts a missing audit reason on its field and never discards on Enter', async () => {
    const reason = await openResolution('return');
    fireEvent.click(screen.getByRole('button', { name: 'Discard entry' }));
    await settle();
    expect(screen.getByText('Enter a reason for the audit trail.')).toBeTruthy();
    expect(reason.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(reason);

    fireEvent.change(reason, { target: { value: 'Price changed while offline' } });
    fireEvent.submit(reason.closest('form') as HTMLFormElement);
    await settle();
    expect(queue.resolveOfflineReturn).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Approve retry' }));
    await settle();
    expect(queue.resolveOfflineReturn).not.toHaveBeenCalled();
    fireEvent.click(
      screen.getByRole('button', { name: 'Manager: resolve_offline_return key-return 20' }),
    );
    await settle();
    expect(queue.resolveOfflineReturn).toHaveBeenCalledWith(
      expect.objectContaining({
        action: 'retry',
        reason: 'Price changed while offline',
        approvalToken: 'manager-token',
      }),
    );
  });

  it('discards a sale with the approval of a manager, bound to that sale', async () => {
    const reason = await openResolution('sale');
    fireEvent.change(reason, { target: { value: 'Rung again' } });
    fireEvent.click(screen.getByRole('button', { name: 'Discard entry' }));
    expect(queue.discardOfflineSale).not.toHaveBeenCalled();
    fireEvent.click(
      screen.getByRole('button', { name: 'Manager: discard_offline_sale key-sale 20' }),
    );
    await settle();
    expect(queue.discardOfflineSale).toHaveBeenCalledWith(
      expect.objectContaining({ approvalToken: 'manager-token', amount: 20, reason: 'Rung again' }),
    );
  });

  it('lands focus, ringed, on the queue once a conflict is resolved', async () => {
    const reason = await openResolution('return');
    fireEvent.change(reason, { target: { value: 'Price changed while offline' } });
    fireEvent.click(screen.getByRole('button', { name: 'Approve retry' }));
    fireEvent.click(screen.getByRole('button', { name: /^Manager: / }));
    await settle();
    await act(async () => {
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });
    const list = screen.getByRole('list', { name: 'Offline sales' });
    expect(document.activeElement).toBe(list);
    expect(list.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('asks before closing drops a typed resolution', async () => {
    const onClose = vi.fn();
    const reason = await openResolution('sale', onClose);
    fireEvent.change(reason, { target: { value: 'Re-rung on a new receipt' } });
    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByText('Drop this resolution?')).toBeTruthy();
    expect(queue.discardOfflineSale).not.toHaveBeenCalled();
  });
});

describe('OfflineQueueSheet sync', () => {
  const syncFrom = async (after: OfflineQueueEntry['status']) => {
    queue.entries = [{ ...conflict('sale'), status: 'pending' }];
    queue.sync.mockImplementationOnce(async () => {
      queue.entries = [{ ...conflict('sale'), status: after }];
      return { synced: after === 'synced' ? 1 : 0, conflicts: 0, remaining: 0 };
    });
    render(<OfflineQueueSheet session={session} onClose={vi.fn()} />);
    await settle();
    const sync = screen.getByRole('button', { name: /Send now/ });
    sync.focus();
    fireEvent.click(sync);
    await settle();
    await act(async () => {
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });
    return sync;
  };

  it('lands focus, ringed, on the queue once nothing is left to sync', async () => {
    await syncFrom('synced');
    const list = screen.getByRole('list', { name: 'Offline sales' });
    expect(document.activeElement).toBe(list);
    expect(list.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('keeps focus on Sync while an entry is still pending', async () => {
    const sync = await syncFrom('pending');
    expect(document.activeElement).toBe(sync);
  });

  it('keeps Sync reachable, and the row on the list, for a booked sale whose kitchen tickets are still open', async () => {
    const booked: OfflineQueueEntry = {
      ...conflict('sale'),
      status: 'synced',
      syncedRecordId: 's-9',
      kitchen: { ticketIds: ['kt-1'] },
    };
    queue.entries = [booked];
    queue.sync.mockImplementationOnce(async () => {
      queue.entries = [{ ...booked, kitchen: { ticketIds: ['kt-1'], closed: true } }];
      return { synced: 0, conflicts: 0, remaining: 0, kitchenClosed: 1 };
    });
    vi.mocked(invalidateErpResources).mockClear();
    render(<OfflineQueueSheet session={session} onClose={vi.fn()} />);
    await settle();
    expect(screen.getByText(/Its kitchen tickets are still open/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Clear from list' })).toBeNull();

    const sync = screen.getByRole('button', { name: 'Send now (1)' }) as HTMLButtonElement;
    expect(sync.disabled).toBe(false);
    fireEvent.click(sync);
    await settle();
    expect(queue.sync).toHaveBeenCalledTimes(1);
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:kds:');
    expect(invalidateErpResources).not.toHaveBeenCalledWith('entity:Sale:');
    expect(screen.queryByText(/Its kitchen tickets are still open/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Clear from list' })).toBeTruthy();
  });

  it('confirms before clearing a synced record from the device', async () => {
    queue.entries = [{ ...conflict('sale'), status: 'synced', syncedRecordId: 's-1' }];
    render(<OfflineQueueSheet session={session} onClose={vi.fn()} />);
    await settle();
    fireEvent.click(screen.getByRole('button', { name: 'Clear from list' }));
    expect(await screen.findByText('Clear offline record from this device?')).toBeTruthy();
  });
});
