// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { VariantPickerDialog } from './VariantPickerDialog';

afterEach(cleanup);

const PRODUCT = { id: 'p-shirt', name: 'Oxford Shirt', price: 40 };
const VARIANTS = [
  { id: 'v-blk-m', product_id: 'p-shirt', name: 'Black / M', sku: 'SH-BM', price: 40 },
  { id: 'v-blk-l', product_id: 'p-shirt', name: 'Black / L', sku: 'SH-BL', price: 45 },
  { id: 'v-wht-m', product_id: 'p-shirt', name: 'White / M', sku: 'SH-WM', price: 40 },
];

describe('VariantPickerDialog', () => {
  it('auto-detects axes, filters by pills, supports quantity and multi-add keep picking', () => {
    const onPick = vi.fn();
    const onClose = vi.fn();
    render(
      <VariantPickerDialog
        open
        product={PRODUCT}
        variants={VARIANTS}
        currency="USD"
        stockByVariant={{ 'v-blk-m': 4, 'v-blk-l': 12, 'v-wht-m': 0 }}
        onPick={onPick}
        onClose={onClose}
      />,
    );

    expect(screen.getByRole('dialog', { name: /Choose variant · Oxford Shirt/ })).toBeTruthy();
    // Auto-detected Size axis & Color axis pills
    fireEvent.click(screen.getByRole('button', { name: 'Black' }));
    fireEvent.click(screen.getByRole('button', { name: 'L' }));

    // Only Black / L remains, auto-selected with +$5.00 price delta
    expect(screen.getByText('+$5.00')).toBeTruthy();

    // Bump quantity to 2 and use Add & keep picking
    fireEvent.click(screen.getByRole('button', { name: 'Increase quantity' }));
    fireEvent.click(screen.getByRole('button', { name: /Add & keep picking/i }));
    expect(onPick).toHaveBeenCalledWith(VARIANTS[1], 2, true);
    expect(screen.getByText('Added 2')).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();

    // Now click primary Add button to add & close
    fireEvent.click(screen.getByRole('button', { name: /Add · \$45\.00/i }));
    expect(onPick).toHaveBeenLastCalledWith(VARIANTS[1], 1, false);
  });

  it('supports in-place variant swap mode', () => {
    const onPick = vi.fn();
    render(
      <VariantPickerDialog
        open
        mode="swap"
        currentVariantId="v-blk-m"
        product={PRODUCT}
        variants={VARIANTS}
        currency="USD"
        onPick={onPick}
        onClose={vi.fn()}
      />,
    );

    expect(screen.getByRole('dialog', { name: /Swap variant · Oxford Shirt/ })).toBeTruthy();
    expect(screen.getByText('Current')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Black \/ L/ }));
    expect(onPick).toHaveBeenCalledWith(VARIANTS[1], 1, false);
  });
});

