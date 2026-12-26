/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { PrintProductCardSheet } from './PrintProductCardSheet';

afterEach(cleanup);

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
    expect(screen.getByRole('button', { name: 'Print card' })).toBeTruthy();
  });
});
