import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/client', () => mocks);

import { draftReorder, loadReorder, transferGroupLink } from './reorderData';

const TRANSFER = {
  from_warehouse_id: 'main',
  to_warehouse_id: 'north',
  product_id: 'p1',
  name: 'Mug',
  on_hand: 0,
  threshold: 5,
  spare: 9,
  quantity: 6,
};
const PURCHASE = {
  product_id: 'p1',
  name: 'Mug',
  supplier_id: 's1',
  warehouse_id: 'north',
  on_hand: 0,
  threshold: 5,
  on_order: 0,
  quantity: 4,
  unit_cost: 2,
  listed: true,
};

afterEach(() => vi.resetAllMocks());

describe('loadReorder', () => {
  it('reads the plan and names its suppliers and warehouses', async () => {
    mocks.callErpFunction.mockResolvedValue({ transfers: [TRANSFER], purchases: [PURCHASE] });
    mocks.listEntities.mockImplementation((entity: string) =>
      Promise.resolve({
        items:
          entity === 'Vendor'
            ? [{ id: 's1', name: 'Acme', status: 'active' }]
            : [
                { id: 'main', name: 'Main' },
                { id: 'north', name: 'North' },
              ],
      }),
    );
    const data = await loadReorder(new AbortController().signal);
    expect(mocks.callErpFunction).toHaveBeenCalledWith('getReorderPlan', {}, expect.anything());
    expect(data.count).toBe(1);
    expect(data.vendors.get('s1')?.['name']).toBe('Acme');
    expect([...data.warehouses]).toEqual([
      ['main', 'Main'],
      ['north', 'North'],
    ]);
    const [group] = data.transfers;
    expect(group && transferGroupLink(group)).toMatch(
      /new-transfer\?from=main&to=north&item=p1%7C%7C6$/,
    );
  });

  it('still plans for someone who may not list warehouses', async () => {
    mocks.callErpFunction.mockResolvedValue({ transfers: [], purchases: [PURCHASE] });
    mocks.listEntities.mockImplementation((entity: string) =>
      entity === 'Vendor' ? Promise.resolve({ items: [] }) : Promise.reject(new Error('forbidden')),
    );
    const data = await loadReorder(new AbortController().signal);
    expect(data.suggestions).toHaveLength(1);
    expect(data.warehouses.size).toBe(0);
  });
});

it('drafts orders under the id it is given', async () => {
  mocks.callErpFunction.mockResolvedValue({ orders: [] });
  await draftReorder('r1', [
    { product_id: 'p1', supplier_id: 's1', description: 'Mug', quantity: 1 },
  ]);
  expect(mocks.callErpFunction).toHaveBeenCalledWith('draftReorderOrders', {
    request_id: 'r1',
    lines: [{ product_id: 'p1', supplier_id: 's1', description: 'Mug', quantity: 1 }],
  });
});
