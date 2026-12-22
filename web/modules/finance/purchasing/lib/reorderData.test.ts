import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  listEntities: vi.fn(),
  callErpFunction: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  listEntities: mocks.listEntities,
  callErpFunction: mocks.callErpFunction,
}));

import { loadReorder } from './reorderData';

type Query = { page?: number; size?: number; filter?: Record<string, unknown> };

beforeEach(() => {
  vi.clearAllMocks();
  mocks.callErpFunction.mockResolvedValue({
    count: 3,
    items: [{ product_id: 'mug', name: 'Mug', sku: 'M', on_hand: 1, threshold: 10 }],
  });
});

describe('loadReorder', () => {
  it('reads what is on order from the open orders’ lines, and says when it was cut short', async () => {
    mocks.listEntities.mockImplementation(async (entity: string, q: Query) => {
      if (entity === 'PurchaseOrder') {
        // The open orders, the newest first.
        return { items: [{ id: 'po-open' }], total: 1, hasMore: false };
      }
      if (entity === 'PurchaseOrderItem') {
        expect(q.filter?.['purchase_order_id']).toEqual({ $in: ['po-open'] });
        expect(q.filter?.['product_id']).toEqual({ $in: ['mug'] });
        return {
          items: [
            { purchase_order_id: 'po-open', product_id: 'mug', quantity: 6, received_quantity: 2 },
          ],
          total: 1,
          hasMore: false,
        };
      }
      if (entity === 'Product') {
        return { items: [{ id: 'mug', name: 'Mug', supplier_id: 's1' }], total: 1, hasMore: false };
      }
      return { items: [], total: 0, hasMore: false };
    });
    mocks.callErpFunction.mockImplementation(async (name: string) =>
      name === 'getSupplierPrices'
        ? { prices: [{ unit_price: 2.5, currency: 'USD', min_quantity: 0, lead_time_days: 9 }] }
        : {
            count: 3,
            items: [{ product_id: 'mug', name: 'Mug', sku: 'M', on_hand: 1, threshold: 10 }],
          },
    );
    const data = await loadReorder(new AbortController().signal);
    expect(data.suggestions[0]?.onOrder).toBe(4);
    // The supplier's own price and delivery time, not the product's.
    expect(data.suggestions[0]).toMatchObject({ unitCost: 2.5, listed: true, leadTimeDays: 9 });
    // Lines are never read product-first, where old orders crowd out open ones.
    const lineReads = mocks.listEntities.mock.calls.filter(([e]) => e === 'PurchaseOrderItem');
    expect(lineReads.every(([, q]) => (q as Query).filter?.['purchase_order_id'])).toBe(true);
    expect(data.lowCut).toBe(true);
    expect(data.read).toBe(1);
    expect(data.onOrderCut).toBe(false);
  });
});
