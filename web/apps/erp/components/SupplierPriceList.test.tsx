/** @vitest-environment happy-dom */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { currentPrices } from '@erp/kit/supplierPrices';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { SupplierPriceList } from './SupplierPriceList';

const api = vi.hoisted(() => ({ listEntities: vi.fn(), fetchEntitiesById: vi.fn() }));
const access = vi.hoisted(() => ({ denied: '' }));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => permission !== access.denied,
}));

const ROWS = [
  { id: 'a', vendor_id: 'mill', product_id: 'flour', unit_price: 4.1, currency: 'USD' },
  {
    id: 'b',
    vendor_id: 'farm',
    product_id: 'flour',
    unit_price: 3.9,
    currency: 'USD',
    min_quantity: 50,
    supplier_sku: 'F-1',
  },
  {
    id: 'c',
    vendor_id: 'mill',
    product_id: 'flour',
    unit_price: 1,
    currency: 'USD',
    valid_to: '2020-01-01',
  },
  {
    id: 'd',
    vendor_id: 'mill',
    product_id: 'flour',
    unit_price: 5,
    currency: 'USD',
    valid_from: '2999-01-01',
  },
];

const show = () =>
  render(
    <MemoryRouter>
      <SupplierPriceList side="product" id="flour" />
    </MemoryRouter>,
  );

beforeEach(() => {
  resetErpResourcesForTests();
  access.denied = '';
  api.listEntities.mockResolvedValue({ items: ROWS, total: ROWS.length });
  api.fetchEntitiesById.mockImplementation(async (_entity: string, ids: string[]) =>
    ids.map((id) => ({ id, name: id === 'mill' ? 'City Mill' : 'Hill Farm' })),
  );
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('compares what suppliers charge, cheapest first, without ended prices', async () => {
  show();
  const prices = (await screen.findAllByRole('listitem')).map((row) => row.textContent);
  expect(prices).toHaveLength(3);
  expect(prices[0]).toContain('Hill Farm');
  expect(prices[0]).toContain('for 50 or more · their code F-1');
  expect(prices[1]).toContain('City Mill');
  expect(prices[2]).toMatch(/From .*2999/);
  expect(screen.getByRole('link', { name: 'All prices' }).getAttribute('href')).toBe(
    '/erp/purchasing/supplier-prices?f.product_id=flour',
  );
});

it('says so when there are none, and reads nothing for a role that sees no orders', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  show();
  expect(await screen.findByText('No prices yet')).toBeTruthy();
  cleanup();
  vi.clearAllMocks();
  access.denied = 'purchaseorder:view';
  show();
  expect(api.listEntities).not.toHaveBeenCalled();
});

it('keeps a price on its last day', () => {
  expect(currentPrices(ROWS, '2020-01-01').map((p) => p.id)).toEqual(['c', 'b', 'a', 'd']);
  expect(currentPrices(ROWS, '2020-01-02').map((p) => p.id)).toEqual(['b', 'a', 'd']);
});
