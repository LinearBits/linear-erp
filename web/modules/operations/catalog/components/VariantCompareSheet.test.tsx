/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { buildVariantCompareRows, VariantCompareSheet } from './VariantCompareSheet';

afterEach(cleanup);

const PRODUCT = { id: 'p1', name: 'Classic Tee', price: 25, cost_price: 10 };
const VARIANTS = [
  {
    id: 'v1',
    name: 'Red / M',
    sku: 'TEE-RED-M',
    pricing_mode: 'fixed',
    price: 25,
    cost_price: 10,
    is_active: true,
    attributes: { color: 'Red', size: 'M' },
  },
  {
    id: 'v2',
    name: 'Blue / M',
    sku: 'TEE-BLU-M',
    pricing_mode: 'fixed',
    price: 30,
    cost_price: 10,
    is_active: true,
    attributes: { color: 'Blue', size: 'M' },
  },
];

describe('VariantCompareSheet', () => {
  it('flags differing rows and toggles differences-only filter', () => {
    const rows = buildVariantCompareRows({
      product: PRODUCT,
      variants: VARIANTS,
      onHand: new Map([
        ['v1', 12],
        ['v2', 4],
      ]),
      currency: 'USD',
      showStock: true,
      showCost: true,
    });
    expect(rows.find((r) => r.key === 'price')?.differs).toBe(true);
    expect(rows.find((r) => r.key === 'margin')?.values[0]).toBe('60%');
    expect(rows.find((r) => r.key === 'attr:size')?.differs).toBe(false);

    render(
      <VariantCompareSheet
        open
        onClose={() => undefined}
        product={PRODUCT}
        variants={VARIANTS}
        onHand={
          new Map([
            ['v1', 12],
            ['v2', 4],
          ])
        }
        currency="USD"
        showStock
      />,
    );

    expect(screen.getByText('Size')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Show differences only' }));
    expect(screen.queryByText('Size')).toBeNull();
    expect(screen.getByText('Color')).toBeTruthy();
  });
});
