/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { dayShortLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { OrderCard, type OrderContext } from './OrderCard';

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(cleanup);

const context: OrderContext = {
  today: '2026-12-02',
  currency: 'EUR',
  supplierName: () => 'Acme',
  approveOutcome: () => undefined,
  canReceive: false,
  canEmail: false,
  canSeeSuppliers: true,
};

describe('OrderCard', () => {
  it('shows an order without a currency in the company currency, as the list does', () => {
    render(
      <MemoryRouter>
        <OrderCard
          order={{ id: 'po-1', order_number: 'PO-1', status: 'draft', total: 1250 }}
          context={context}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText(formatMoney(1250, 'EUR'))).toBeTruthy();
  });

  it('shows when a late order was expected as a short calendar day', () => {
    render(
      <MemoryRouter>
        <OrderCard
          order={{
            id: 'po-2',
            order_number: 'PO-2',
            status: 'sent',
            total: 10,
            expected_at: '2026-11-24T23:30:00Z',
          }}
          context={context}
        />
      </MemoryRouter>,
    );
    const line = screen.getByText(/^Late · expected/);
    const day = line.querySelector('time');
    expect(day?.getAttribute('dateTime')).toBe('2026-11-24');
    expect(day?.textContent).toBe(dayShortLabel('2026-11-24'));
    expect(day?.getAttribute('title')).toContain('2026');
  });
});
