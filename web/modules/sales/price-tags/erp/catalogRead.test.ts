import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { EntityPage } from '@erp-platform/api/client';
import {
  CATALOG_PRODUCT_FIELDS,
  CATALOG_SEARCH_FIELDS,
  CATALOG_TILL_FILTER,
} from './catalogProducts';
import {
  catalogErrorText,
  readAll,
  readMatchingProducts,
  readTillPrices,
  withVariantsAndNames,
} from './catalogRead';

const client = vi.hoisted(() => ({
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
  callErpFunction: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => client);

function page(ids: readonly string[], hasMore: boolean): EntityPage {
  return {
    items: ids.map((id) => ({ id, name: id })),
    total: 0,
    page: 1,
    size: ids.length,
    hasMore,
  };
}

beforeEach(() => {
  client.listEntities.mockReset();
  client.fetchEntitiesById.mockReset();
  client.callErpFunction.mockReset();
});

describe('readAll', () => {
  it('reads page after page until the list ends', async () => {
    const pages = [page(['a', 'b'], true), page(['c'], false)];
    const load = vi.fn((n: number) => Promise.resolve(pages[n - 1]!));
    const result = await readAll(load, 10);
    expect(load).toHaveBeenCalledTimes(2);
    expect(result.records.map((record) => record.id)).toEqual(['a', 'b', 'c']);
    expect(result.truncated).toBe(false);
  });

  it('stops at the cap and says the list was cut', async () => {
    const load = vi.fn(() => Promise.resolve(page(['a', 'b', 'c'], true)));
    const result = await readAll(load, 4);
    expect(load).toHaveBeenCalledTimes(2);
    expect(result.records).toHaveLength(4);
    expect(result.truncated).toBe(true);
  });

  it('stops on an empty page even when the server says there is more', async () => {
    const load = vi.fn(() => Promise.resolve(page([], true)));
    expect(await readAll(load, 4)).toEqual({ records: [], truncated: false });
    expect(load).toHaveBeenCalledOnce();
  });
});

describe('readMatchingProducts', () => {
  it('searches only what the till sells, with the import fields', async () => {
    client.listEntities.mockResolvedValueOnce(page(['p1'], false));
    const signal = new AbortController().signal;
    const records = await readMatchingProducts('milk', signal);
    expect(records.map((record) => record.id)).toEqual(['p1']);
    expect(client.listEntities).toHaveBeenCalledWith('Product', {
      page: 1,
      size: 100,
      sort: 'name',
      q: 'milk',
      searchFields: CATALOG_SEARCH_FIELDS,
      filter: { is_active: true, available_in_pos: true },
      fields: CATALOG_PRODUCT_FIELDS,
      signal,
    });
  });

  it('lists every product without a query', async () => {
    client.listEntities.mockResolvedValueOnce(page([], false));
    await readMatchingProducts('', new AbortController().signal);
    expect(client.listEntities).toHaveBeenCalledWith(
      'Product',
      expect.objectContaining({
        q: undefined,
        searchFields: undefined,
        filter: CATALOG_TILL_FILTER,
      }),
    );
  });
});

describe('catalogErrorText', () => {
  it('shows the error message, or a fallback when there is none', () => {
    expect(catalogErrorText(new Error('Forbidden'))).toBe('Forbidden');
    expect(catalogErrorText(new Error(''))).toBe('The Catalog could not be read. Try again.');
    expect(catalogErrorText('nope')).toBe('The Catalog could not be read. Try again.');
  });
});

describe('withVariantsAndNames', () => {
  it('reads category and brand names in chunks the page cap cannot cut off', async () => {
    const products = Array.from({ length: 650 }, (_, i) => ({
      id: `p${i}`,
      name: `Product ${i}`,
      category_id: `c${i}`,
      brand_id: `b${i}`,
    }));
    client.fetchEntitiesById.mockImplementation((_entity: string, ids: readonly string[]) =>
      Promise.resolve(ids.slice(0, 500).map((id) => ({ id, name: `Name ${id}` }))),
    );
    const { names } = await withVariantsAndNames(products, new AbortController().signal);
    expect(names.categories.size).toBe(650);
    expect(names.brands.get('b649')).toBe('Name b649');
    for (const [, ids] of client.fetchEntitiesById.mock.calls) {
      expect((ids as readonly string[]).length).toBeLessThanOrEqual(100);
    }
  });
});

describe('readTillPrices', () => {
  const tee = { id: 't1', name: 'Tee', product_type: 'variant', price: 10 };
  const entries = [
    { product: { id: 'p1', name: 'Rice', price: 12.5 }, variants: [] },
    {
      product: tee,
      variants: [
        { id: 'v1', product_id: 't1', name: 'S', is_active: true },
        { id: 'v2', product_id: 't1', name: 'M', is_active: false },
      ],
    },
  ];

  it('prices every printed row as the till does, by tag product id', async () => {
    client.callErpFunction.mockResolvedValue({
      items: [{ final_price: '9.99' }, { final_price: 8 }],
    });
    const prices = await readTillPrices(entries, new AbortController().signal);
    expect(client.callErpFunction).toHaveBeenCalledWith(
      'resolveBulkPrices',
      {
        channel: 'pos',
        items: [
          { product_id: 'p1', variant_id: '', quantity: 1 },
          { product_id: 't1', variant_id: 'v1', quantity: 1 },
        ],
      },
      expect.any(AbortSignal),
    );
    expect([...prices]).toEqual([
      ['erp-p1', 9.99],
      ['erp-variant-v1', 8],
    ]);
  });

  it('reads a long list in chunks', async () => {
    const many = Array.from({ length: 250 }, (_, i) => ({
      product: { id: `p${i}`, name: `P${i}` },
      variants: [],
    }));
    client.callErpFunction.mockImplementation((_name: string, payload: { items: unknown[] }) =>
      Promise.resolve({ items: payload.items.map(() => ({ final_price: '1' })) }),
    );
    const prices = await readTillPrices(many, new AbortController().signal);
    expect(prices.size).toBe(250);
    expect(client.callErpFunction).toHaveBeenCalledTimes(3);
  });

  it('fails rather than print a price the till would not charge', async () => {
    client.callErpFunction.mockResolvedValue({
      items: [{ final_price: '9.99' }, { error: 'variant not found: v1' }],
    });
    await expect(readTillPrices(entries, new AbortController().signal)).rejects.toThrow(
      'The till price of “Tee — S” could not be read: variant not found: v1.',
    );
    client.callErpFunction.mockResolvedValue({ items: [{ final_price: '' }, { final_price: 1 }] });
    await expect(readTillPrices(entries, new AbortController().signal)).rejects.toThrow(
      /“Rice” could not be read: no price/,
    );
    client.callErpFunction.mockResolvedValue({ items: [{ final_price: '1' }] });
    await expect(readTillPrices(entries, new AbortController().signal)).rejects.toThrow(
      'The till prices could not be read. Try again.',
    );
  });
});
