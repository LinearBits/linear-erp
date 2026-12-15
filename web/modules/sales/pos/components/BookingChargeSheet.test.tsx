// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

let bookings: unknown = { items: [], total: 0 };
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: bookings, error: null, loading: false, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ getEntity: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp/components/Sheet', () => ({
  Sheet: ({ children, footer }: { children: React.ReactNode; footer: React.ReactNode }) => (
    <div>
      {children}
      {footer}
    </div>
  ),
}));

import { getEntity } from '@erp-platform/api/client';
import { BookingChargeSheet } from './BookingChargeSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const ROWS = [
  { id: 'ap-1', name: 'Haircut', status: 'confirmed', service_id: 's1' },
  { id: 'ap-2', name: 'Colour', status: 'completed', service_id: 's1', invoice_id: 'inv-1' },
  { id: 'ap-3', name: 'Trim', status: 'cancelled', service_id: 's1' },
  { id: 'ap-4', name: 'Shave', status: 'scheduled', service_id: 's1' },
];

describe('BookingChargeSheet', () => {
  it('offers only bookings nothing billed and not already in the cart', () => {
    bookings = { items: ROWS, total: 4 };
    render(
      <BookingChargeSheet
        customerId="c1"
        inCart={new Set(['ap-4'])}
        onAdd={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText('Haircut')).toBeTruthy();
    expect(screen.queryByText('Colour')).toBeNull();
    expect(screen.queryByText('Trim')).toBeNull();
    expect(screen.queryByText('Shave')).toBeNull();
  });

  it('adds a line for the booking with its service product', async () => {
    bookings = { items: [ROWS[0]], total: 1 };
    vi.mocked(getEntity).mockImplementation(async (entity: string) =>
      entity === 'BookingService'
        ? { id: 's1', name: 'Haircut', product_id: 'p1' }
        : { id: 'p1', name: 'Haircut service', price: 30 },
    );
    const onAdd = vi.fn();
    render(
      <BookingChargeSheet customerId="c1" inCart={new Set()} onAdd={onAdd} onClose={vi.fn()} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onAdd).toHaveBeenCalled());
    expect(onAdd.mock.calls[0]?.[0]).toMatchObject({
      productId: 'p1',
      appointmentId: 'ap-1',
      quantity: 1,
    });
  });

  it('says why a booking whose service sells no product cannot be charged here', async () => {
    bookings = { items: [ROWS[0]], total: 1 };
    vi.mocked(getEntity).mockResolvedValue({ id: 's1', name: 'Haircut' });
    const onAdd = vi.fn();
    render(
      <BookingChargeSheet customerId="c1" inCart={new Set()} onAdd={onAdd} onClose={vi.fn()} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(screen.getByText(/not sold as a product/)).toBeTruthy());
    expect(onAdd).not.toHaveBeenCalled();
  });
});
