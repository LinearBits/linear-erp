// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { PriceSimulatorSheet } from './PriceSimulatorSheet';

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(async () => ({
    final_price: '42',
    base_price: '50',
    price_source: 'price_list:Wholesale',
  })),
}));

vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

afterEach(() => {
  cleanup();
  vi.mocked(callErpFunction).mockClear();
});

describe('PriceSimulatorSheet', () => {
  it('announces the resolved price and drops it once the product changes', async () => {
    render(
      <PriceSimulatorSheet
        open
        onClose={() => {}}
        priceListId="pl-1"
        money={(value) => `$${value}`}
      />,
    );
    const status = screen.getByRole('status');
    expect(status.textContent).toBe('');

    const product = screen.getByRole('textbox', { name: 'Product' });
    fireEvent.change(product, { target: { value: 'p-1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Resolve price' }));
    expect(await screen.findByText('$42')).toBeTruthy();
    expect(status.textContent).toContain('$42');
    expect(status.textContent).toContain('List: Wholesale');
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      product_id: 'p-1',
      active_price_list_id: 'pl-1',
    });

    fireEvent.change(product, { target: { value: 'p-2' } });
    expect(screen.queryByText('$42')).toBeNull();
    expect(screen.getByRole('status')).toBe(status);
  });

  it('resolves on Enter once a product is picked, and not before', async () => {
    render(
      <PriceSimulatorSheet
        open
        onClose={() => {}}
        priceListId="pl-1"
        money={(value) => `$${value}`}
      />,
    );
    const quantity = screen.getByRole('spinbutton', { name: 'Quantity' });
    fireEvent.submit(quantity.closest('form')!);
    expect(callErpFunction).not.toHaveBeenCalled();

    fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
      target: { value: 'p-1' },
    });
    fireEvent.change(quantity, { target: { value: '12' } });
    fireEvent.submit(quantity.closest('form')!);
    expect(await screen.findByText('$42')).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledWith(
      'resolvePrice',
      expect.objectContaining({ product_id: 'p-1', quantity: 12, active_price_list_id: 'pl-1' }),
    );
  });
});
