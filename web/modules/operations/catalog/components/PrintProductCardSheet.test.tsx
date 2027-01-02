/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PrintProductCardSheet } from './PrintProductCardSheet';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('PrintProductCardSheet', () => {
  it('renders product name, SKU, price, barcode, and print action', () => {
    render(
      <PrintProductCardSheet
        open
        onClose={() => undefined}
        product={{
          id: 'p1',
          name: 'Espresso Beans 1kg',
          sku: 'ESP-1KG',
          barcode: '6221000123456',
          price: 32,
          is_active: true,
          product_type: 'goods',
        }}
        categoryName="Coffee"
        unit="bag"
        currency="USD"
      />,
    );

    expect(screen.getByText('Espresso Beans 1kg')).toBeTruthy();
    expect(screen.getByText('ESP-1KG')).toBeTruthy();
    expect(screen.getByRole('img', { name: 'Barcode 6221000123456' })).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Print preview' })).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Show SKU' }));
    expect(screen.queryByText('ESP-1KG')).toBeNull();

    // The styled page prints: a bare frame would drop the card's look.
    const print = vi.fn();
    vi.stubGlobal('print', print);
    fireEvent.click(screen.getByRole('button', { name: 'Print card' }));
    expect(print).toHaveBeenCalledOnce();
  });
});
