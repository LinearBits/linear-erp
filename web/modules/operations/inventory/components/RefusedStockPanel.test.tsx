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

  it('only lists the postings for a role that cannot move stock', () => {
    rows = [ROW];
    render(<RefusedStockPanel canEdit={false} />);
    expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull();
  });
});
