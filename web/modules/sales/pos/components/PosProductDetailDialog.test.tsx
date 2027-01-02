// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { callErpFunction, getEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { PosProductDetailDialog } from './PosProductDetailDialog';

const mockCan = vi.fn<(perm?: string) => boolean>(() => true);
const mockRole = vi.fn<() => string | undefined>(() => 'tenant_admin');

vi.mock('@linearbits/sdk/ui', async () => {
  const actual = await vi.importActual<typeof import('@linearbits/sdk/ui')>('@linearbits/sdk/ui');
  return { ...actual, useToast: () => ({ push: vi.fn() }) };
});

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => mockCan,
  useErpRole: () => mockRole(),
}));

vi.mock('@erp-platform/api/client', () => ({
  getEntity: vi.fn(async () => ({
    id: 'p-1',
    name: 'Organic Mint',
    sku: 'MINT-01',
    barcode: '6223000710470',
    price: 45,
    tax_rate: 14,
    unit_of_measure: 'kg',
    track_inventory: true,
    available_in_pos: true,
    description: 'Fresh dried mint',
    updated_at: '2027-01-01T10:00:00Z',
  })),
  listEntities: vi.fn(async (entity: string) => {
    if (entity === 'Warehouse') {
      return {
        items: [{ id: 'wh-1', name: 'Main Warehouse', code: 'MAIN' }],
        total: 1,
        hasMore: false,
      };
    }
    if (entity === 'StockLevel') {
      return {
        items: [
          {
            id: 'sl-1',
            warehouse_id: 'wh-1',
            product_id: 'p-1',
            quantity_on_hand: 18,
            reserved_quantity: 0,
          },
        ],
        total: 1,
        hasMore: false,
      };
    }
    return { items: [], total: 0, hasMore: false };
  }),
  updateEntity: vi.fn(async (_entity: string, id: string, patch: Record<string, unknown>) => ({
    id,
    ...patch,
  })),
  callErpFunction: vi.fn(async () => ({ status: 'applied' })),
}));

beforeEach(() => {
  resetErpResourcesForTests();
  mockCan.mockReturnValue(true);
  mockRole.mockReturnValue('tenant_admin');
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PosProductDetailDialog', () => {
  const sampleProduct = {
    id: 'p-1',
    name: 'Organic Mint',
    sku: 'MINT-01',
    barcode: '6223000710470',
    price: 45,
    unit_of_measure: 'kg',
    track_inventory: true,
  };

  it('shows embedded Code 128 barcode, live warehouse stock, and role capabilities', async () => {
    render(
      <PosProductDetailDialog
        open
        product={sampleProduct}
        currency="EGP"
        currentWarehouseId="wh-1"
        onAddToCart={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText('Main Warehouse')).toBeTruthy();
    expect(screen.getByText('18 in stock')).toBeTruthy();
    expect(screen.getByRole('img', { name: 'Barcode 6223000710470' })).toBeTruthy();
    expect(screen.getByText('Can edit product')).toBeTruthy();
    expect(screen.getByText('Can adjust stock')).toBeTruthy();
  });

  it('allows updating product price & barcode from POS when role has edit permission', async () => {
    const onUpdated = vi.fn();
    render(
      <PosProductDetailDialog
        open
        product={sampleProduct}
        currency="EGP"
        currentWarehouseId="wh-1"
        onAddToCart={vi.fn()}
        onUpdated={onUpdated}
        onClose={vi.fn()}
      />,
    );
    await screen.findByText('Main Warehouse');
    fireEvent.click(screen.getByRole('tab', { name: 'Quick Edit' }));
    const priceInput = screen.getByLabelText(/Selling price/i);
    fireEvent.change(priceInput, { target: { value: '55' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save product' }));
    await waitFor(() => expect(updateEntity).toHaveBeenCalledTimes(1));
    expect(vi.mocked(updateEntity).mock.calls[0]?.[2]).toMatchObject({ price: 55 });
    expect(onUpdated).toHaveBeenCalledTimes(1);
  });

  it('allows posting a stock adjustment from POS when role has inventory permission', async () => {
    render(
      <PosProductDetailDialog
        open
        product={sampleProduct}
        currency="EGP"
        currentWarehouseId="wh-1"
        onAddToCart={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    await screen.findByText('Main Warehouse');
    fireEvent.click(screen.getByRole('tab', { name: 'Adjust Stock' }));
    fireEvent.change(screen.getByLabelText(/Quantity/i), { target: { value: '12' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply stock change' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith(
        'adjustStock',
        expect.objectContaining({
          product_id: 'p-1',
          warehouse_id: 'wh-1',
          adjustment_type: 'add',
          quantity: 12,
        }),
      ),
    );
  });

  it('locks edit & stock adjustment tabs when role is cashier read-only', async () => {
    mockCan.mockReturnValue(false);
    mockRole.mockReturnValue('cashier');
    render(
      <PosProductDetailDialog
        open
        product={sampleProduct}
        currency="EGP"
        currentWarehouseId="wh-1"
        onAddToCart={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    await screen.findByText('Product read-only');
    expect(screen.getByText('Stock read-only')).toBeTruthy();
    fireEvent.click(screen.getByRole('tab', { name: 'Quick Edit (Locked)' }));
    expect(screen.getByText(/Quick edit requires product edit permission/i)).toBeTruthy();
    expect(getEntity).toHaveBeenCalled();
    expect(listEntities).toHaveBeenCalled();
  });
});
