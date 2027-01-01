// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RecentShiftSalesDrawer } from './RecentShiftSalesDrawer';

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) =>
    key?.startsWith('pos:shift-sales:')
      ? {
          data: {
            items: [
              {
                id: 'sale-1',
                invoice_number: 'INV-101',
                customer_name: 'Mona',
                total: 42,
                status: 'completed',
                payment_method: 'cash',
                created_at: '2026-11-18T10:00:00Z',
              },
            ],
            total: 1,
          },
          error: null,
          loading: false,
          reload: vi.fn(),
        }
      : { data: undefined, error: null, loading: false, reload: vi.fn() },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'c1', name: 'Noor Shop' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('./PrintedReceipt', () => ({
  PrintedReceipt: ({ saleId }: { saleId: string }) => (
    <div data-testid="printed-receipt-preview">Preview {saleId}</div>
  ),
}));

afterEach(cleanup);

describe('RecentShiftSalesDrawer', () => {
  it('shows sale summary on the left and print preview on the right when a sale is selected', () => {
    render(
      <RecentShiftSalesDrawer
        session={{ id: 'sess-1', register_name: 'Main Till' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /INV-101/ }));
    expect(screen.getByRole('button', { name: /Gift receipt/ })).toBeTruthy();
    const preview = screen.getByRole('region', { name: 'Print preview' });
    expect(preview.textContent).toContain('Preview sale-1');
  });
});
