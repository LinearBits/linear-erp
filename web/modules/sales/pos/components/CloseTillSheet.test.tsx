// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { listOfflineEntries, syncOfflineEntries } from '../lib/offlineQueue';
import { closeTill, fetchTillSummary } from '../lib/posApi';
import { CloseTillSheet } from './CloseTillSheet';

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return { ...real, fetchTillSummary: vi.fn(), closeTill: vi.fn() };
});
vi.mock('../lib/offlineQueue', async (actual) => ({
  ...(await actual<typeof import('../lib/offlineQueue')>()),
  listOfflineEntries: vi.fn(async () => []),
  syncOfflineEntries: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (actual) => ({
  ...(await actual<typeof import('@erp/hooks/useErpSession')>()),
  useErpCurrency: () => 'USD',
  useErpRole: () => 'cashier',
}));

describe('CloseTillSheet', () => {
  afterEach(cleanup);
  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(listOfflineEntries).mockReset();
    vi.mocked(listOfflineEntries).mockResolvedValue([]);
    vi.mocked(closeTill).mockReset();
  });

  it('shows the cash sales a blind close keeps back as Hidden, not as zero', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValue({
      expectedCash: null,
      openingBalance: 100,
      totalSales: null,
      totalTax: null,
      totalRefunds: null,
      totalCash: null,
      totalCard: null,
      cashIn: 0,
      cashOut: 0,
      transactions: 4,
      lateSales: { count: 0, total: 0 },
      lateReturns: { count: 0, total: 0 },
    });
    render(
      <CloseTillSheet
        session={{ id: 'sess-1', register_name: 'Front till', session_number: 'S-001' }}
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText('Hidden until the count (blind close)')).toBeTruthy();
    expect(screen.getByText('Hidden')).toBeTruthy();
    expect(screen.getByText('$100.00')).toBeTruthy();
  });

  it('does not close while a sale of this shift waits in the offline queue', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValue({
      expectedCash: 120,
      openingBalance: 100,
      totalSales: 20,
      totalTax: 0,
      totalRefunds: 0,
      totalCash: 20,
      totalCard: 0,
      cashIn: 0,
      cashOut: 0,
      transactions: 1,
      lateSales: { count: 0, total: 0 },
      lateReturns: { count: 0, total: 0 },
    });
    vi.mocked(listOfflineEntries).mockResolvedValue([
      { sessionId: 'sess-1', status: 'pending' },
      { sessionId: 'sess-other', status: 'pending' },
      { sessionId: 'sess-1', status: 'synced' },
    ] as unknown as Awaited<ReturnType<typeof listOfflineEntries>>);
    render(
      <CloseTillSheet
        session={{ id: 'sess-1', register_id: 'reg-1', register_name: 'Front till' }}
        onClose={vi.fn()}
      />,
    );
    await screen.findByText('$120.00');
    fireEvent.change(screen.getByLabelText(/counted/i), { target: { value: '120' } });
    fireEvent.submit(document.querySelector('form')!);
    expect(
      await screen.findByText(/1 sale or return saved offline on this till has not synced/),
    ).toBeTruthy();
    expect(listOfflineEntries).toHaveBeenCalledWith('reg-1');
    expect(closeTill).not.toHaveBeenCalled();
  });

  const summary = {
    expectedCash: 120,
    openingBalance: 100,
    totalSales: 20,
    totalTax: 0,
    totalRefunds: 0,
    totalCash: 20,
    totalCard: 0,
    cashIn: 0,
    cashOut: 0,
    transactions: 1,
    lateSales: { count: 0, total: 0 },
    lateReturns: { count: 0, total: 0 },
  };
  type Rows = Awaited<ReturnType<typeof listOfflineEntries>>;

  it('warns before the count, lets a manager sync the till’s queue, then closes', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValue(summary);
    // Saved by the cashier's sign-in; the manager closing the shift sees it too.
    vi.mocked(listOfflineEntries)
      .mockResolvedValueOnce([{ sessionId: 'sess-1', status: 'pending' }] as unknown as Rows)
      .mockResolvedValue([{ sessionId: 'sess-1', status: 'synced' }] as unknown as Rows);
    vi.mocked(syncOfflineEntries).mockResolvedValue({ synced: 1, conflicts: 0, remaining: 0 });
    vi.mocked(closeTill).mockResolvedValue({} as never);
    render(
      <CloseTillSheet
        session={{ id: 'sess-1', register_id: 'reg-1', register_name: 'Front till' }}
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByRole('status')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Sync now' }));
    await waitFor(() =>
      expect(syncOfflineEntries).toHaveBeenCalledWith('reg-1', expect.anything()),
    );
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Sync now' })).toBeNull());

    fireEvent.change(screen.getByLabelText(/counted/i), { target: { value: '120' } });
    fireEvent.submit(document.querySelector('form')!);
    await waitFor(() => expect(closeTill).toHaveBeenCalled());
  });

  it('does not close while an offline sale of this shift awaits a supervisor', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValue(summary);
    vi.mocked(listOfflineEntries).mockResolvedValue([
      { sessionId: 'sess-1', status: 'conflict' },
    ] as unknown as Rows);
    render(
      <CloseTillSheet
        session={{ id: 'sess-1', register_id: 'reg-1', register_name: 'Front till' }}
        onClose={vi.fn()}
      />,
    );
    await screen.findByText('$120.00');
    expect(screen.queryByRole('button', { name: 'Sync now' })).toBeNull();
    fireEvent.change(screen.getByLabelText(/counted/i), { target: { value: '120' } });
    fireEvent.submit(document.querySelector('form')!);
    expect(await screen.findByText(/was refused\. A supervisor resolves it/)).toBeTruthy();
    expect(closeTill).not.toHaveBeenCalled();
  });
});
