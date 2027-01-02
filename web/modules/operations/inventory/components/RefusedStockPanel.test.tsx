// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

let rows: unknown = [];
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: rows, error: null, loading: false, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { REFUSED_STOCK_KEY, RefusedStockPanel } from './RefusedStockPanel';

const ROW = {
  id: 'd1',
  invoice_id: 'inv-1',
  invoice_number: 'INV-0042',
  operation: 'issue_invoice',
  reason: 'Not enough stock of Chair',
  failed_at: '2026-12-15T09:00:00Z',
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('RefusedStockPanel', () => {
  it('shows nothing when no stock posting was refused', () => {
    rows = [];
    const { container } = render(<RefusedStockPanel canEdit />);
    expect(container.textContent).toBe('');
  });

  it('retries a refused posting and keeps a refusal beside it', async () => {
    rows = [ROW];
    vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('Still not enough stock'));
    render(<RefusedStockPanel canEdit />);
    expect(screen.getByText(/INV-0042/)).toBeTruthy();
    expect(screen.getByText('Not enough stock of Chair')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toContain('Still not enough stock'),
    );
    expect(callErpFunction).toHaveBeenCalledWith('retryRefusedStockPosting', { id: 'd1' });

    vi.mocked(callErpFunction).mockResolvedValueOnce({});
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    await waitFor(() => expect(invalidateErpResources).toHaveBeenCalledWith(REFUSED_STOCK_KEY));
    expect(callErpFunction).toHaveBeenLastCalledWith('dismissRefusedStockPosting', { id: 'd1' });
  });

  it('moves the serial numbers and batches a person chooses', async () => {
    rows = [
      {
        ...ROW,
        reason: 'Phone is tracked by serial number: choose 1 serial number(s) for it, 0 chosen',
        lines: [
          {
            line: 0,
            product_id: 'phone',
            product_name: 'Phone',
            quantity: 1,
            tracked_by: 'serial',
            warehouse_id: 'w1',
            shipped: { serial_numbers: ['P1', 'P2'], batches: [] },
          },
          {
            line: 2,
            product_id: 'milk',
            product_name: 'Milk',
            quantity: 3,
            tracked_by: 'batch',
            warehouse_id: 'w1',
            shipped: {
              serial_numbers: [],
              batches: [
                { batch_number: 'M1', quantity: 4 },
                { batch_number: 'M2', quantity: 1 },
              ],
            },
          },
        ],
      },
    ];
    render(<RefusedStockPanel canEdit />);
    fireEvent.click(screen.getByRole('button', { name: 'Choose units' }));
    fireEvent.click(screen.getByRole('button', { name: 'Move stock' }));
    expect(screen.getByText('Choose 1 serial number; 0 chosen.')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('checkbox', { name: 'P2' }));
    fireEvent.change(screen.getByLabelText('Quantity from batch M1, Milk'), {
      target: { value: '3' },
    });
    vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('P2 is not on this invoice'));
    fireEvent.click(screen.getByRole('button', { name: 'Move stock' }));
    await waitFor(() => expect(screen.getByText('P2 is not on this invoice')).toBeTruthy());

    vi.mocked(callErpFunction).mockResolvedValueOnce({});
    fireEvent.click(screen.getByRole('button', { name: 'Move stock' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Move stock' })).toBeNull());
    expect(callErpFunction).toHaveBeenLastCalledWith('retryRefusedStockPosting', {
      id: 'd1',
      lines: [
        { line: 0, serial_numbers: ['P2'] },
        { line: 2, batches: [{ batch_number: 'M1', quantity: 3 }] },
      ],
    });
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:StockLevel:');
  });

  it('only lists the postings for a role that cannot move stock', () => {
    rows = [ROW];
    render(<RefusedStockPanel canEdit={false} />);
    expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull();
  });

  it('ignores synchronous double clicks on Retry and clears picked units when switching warehouse', async () => {
    let finishRetry!: (v: unknown) => void;
    vi.mocked(callErpFunction).mockImplementation(
      () =>
        new Promise((r) => {
          finishRetry = r;
        }),
    );
    rows = [
      {
        ...ROW,
        lines: [
          {
            line: 0,
            product_id: 'phone',
            product_name: 'Phone',
            quantity: 1,
            tracked_by: 'serial',
            warehouse_id: '',
            shipped: { serial_numbers: ['P1', 'P2'], batches: [] },
          },
        ],
      },
    ];
    render(<RefusedStockPanel canEdit />);
    const retry = screen.getByRole('button', { name: 'Retry' });
    fireEvent.click(retry);
    fireEvent.click(retry);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    finishRetry({});
    await waitFor(() => expect(invalidateErpResources).toHaveBeenCalledWith(REFUSED_STOCK_KEY));
  });
});
