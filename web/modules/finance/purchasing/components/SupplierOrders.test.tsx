/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import { SupplierOrders } from './SupplierOrders';

afterEach(cleanup);

function Where() {
  const location = useLocation();
  return <p data-testid="where">{`${location.pathname}${location.search}`}</p>;
}

function renderOrders(
  orders: readonly ErpRecord[],
  onRetry = vi.fn(),
  error: string | null = 'Server unavailable',
) {
  render(
    <MemoryRouter initialEntries={['/erp/purchasing/suppliers/s1']}>
      <Routes>
        <Route
          path="/erp/purchasing/suppliers/:id"
          element={
            <SupplierOrders
              supplierId="s1"
              name="Acme"
              orders={orders}
              loading={false}
              error={error}
              onRetry={onRetry}
              today="2026-12-02"
              currency="USD"
            />
          }
        />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
  return onRetry;
}

describe('SupplierOrders', () => {
  it('shows the section failure card in place of the table when no orders loaded', () => {
    const onRetry = renderOrders([]);
    const alert = screen.getByRole('alert');
    expect(alert.contains(screen.getByText("Could not load this supplier's orders."))).toBe(true);
    expect(alert.textContent).toContain('Server unavailable');
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('keeps the orders it has under a quiet one-line notice when a refresh fails', () => {
    const onRetry = renderOrders([{ id: 'po-1', order_number: 'PO-1', status: 'sent', total: 40 }]);
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain(
      "Could not load this supplier's orders. Server unavailable",
    );
    expect(screen.getByRole('table')).toBeTruthy();
    expect(screen.getByText('PO-1')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('prints the heading and the open-only choice, not the link away', () => {
    renderOrders([], vi.fn(), null);
    const bar = screen.getByRole('group', { name: 'Purchase orders view' });
    expect(bar.getAttribute('data-print')).toBe('params');
    expect(screen.getByRole('link', { name: 'All their orders' }).getAttribute('data-print')).toBe(
      'hide',
    );
  });
});

describe('SupplierOrders keyboard', () => {
  it('opens the order under the j/k cursor with Enter', () => {
    renderOrders(
      [
        { id: 'po-1', order_number: 'PO-1', status: 'sent', total: 40, issued_at: '2026-11-02' },
        { id: 'po-2', order_number: 'PO-2', status: 'draft', total: 10 },
      ],
      vi.fn(),
      null,
    );
    const table = screen.getByRole('table');
    expect(table.querySelector('time[datetime="2026-11-02"]')).toBeTruthy();
    const undated = within(table).getByText('PO-2').closest('tr');
    expect(undated?.querySelector('time')).toBeNull();
    expect(undated?.textContent).toContain('—');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'j' });
    });
    expect(table.querySelector('tr[data-active="true"]')?.textContent).toContain('PO-1');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'Enter' });
    });
    expect(screen.getByTestId('where').textContent).toBe('/erp/purchasing/order?id=po-1');
  });
});
