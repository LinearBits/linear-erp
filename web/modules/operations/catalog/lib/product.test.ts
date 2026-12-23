import { describe, expect, it } from 'vitest';
import {
  bulkUpdateToast,
  catalogStatus,
  describeFields,
  formatMargin,
  healthChipTone,
  holdsStock,
  marginTone,
  movementTypeFilter,
  onHandByVariant,
  pricingModeOf,
  productTab,
  productTypeLabel,
  purchasesBySupplier,
  readHistory,
  sortMovements,
  taxRateOf,
  variantPrice,
} from './product';

describe('catalog product helpers', () => {
  it('prices a variant by its pricing mode', () => {
    const product = { price: 10 };
    expect(variantPrice(product, { pricing_mode: 'same', price: 99 })).toBe(10);
    expect(variantPrice(product, { pricing_mode: 'extra', price_extra: 2.5 })).toBe(12.5);
    expect(variantPrice(product, { pricing_mode: 'fixed', price: 7 })).toBe(7);
    expect(variantPrice(product, {})).toBe(10);
  });

  it('prices a variant the way the till charges it', () => {
    const product = { price: 10 };
    expect(variantPrice(product, { pricing_mode: 'extra', price_extra: -15 })).toBe(0);
    expect(variantPrice(product, { pricing_mode: 'fixed', price: 0 })).toBe(10);
    expect(variantPrice(product, { pricing_mode: 'fixed' })).toBe(10);
    expect(variantPrice(product, { pricing_mode: '', price: 99 })).toBe(10);
    expect(variantPrice(product, { pricing_mode: 'own', price: 99 })).toBe(10);
    expect(pricingModeOf({ pricing_mode: 'fixed' })).toBe('fixed');
    expect(pricingModeOf({ pricing_mode: '' })).toBe('same');
    expect(pricingModeOf({ pricing_mode: 'weird' })).toBe('same');
    expect(pricingModeOf({})).toBe('same');
  });

  it('knows which products keep stock', () => {
    expect(holdsStock({ product_type: 'standard' })).toBe(true);
    expect(holdsStock({ product_type: 'service' })).toBe(false);
    expect(holdsStock({ track_inventory: false })).toBe(false);
    expect(holdsStock({ product_type: 'bundle', track_inventory: true })).toBe(false);
    expect(productTypeLabel('bundle')).toBe('Bundle or recipe');
    expect(productTypeLabel('variant')).toBe('Has variants');
    expect(productTypeLabel('odd')).toBe('Standard');
  });

  it('reads edit history newest first without bookkeeping fields', () => {
    const { entries, total } = readHistory({
      items: [
        {
          id: '1',
          created_at: '2026-11-01T00:00:00Z',
          changed_fields: ['price', 'updated_at'],
          edited_by: 'Sam',
        },
        {
          id: '2',
          created_at: '2026-11-02T00:00:00Z',
          changed_fields: [],
          entity_type: 'productvariant',
          is_rollback: true,
        },
      ],
      total: 9,
    });
    expect(total).toBe(9);
    expect(entries.map((e) => e.id)).toEqual(['2', '1']);
    expect(entries[1]?.fields).toEqual(['price']);
    expect(entries[0]).toMatchObject({ variant: true, rollback: true });
    expect(readHistory(null)).toEqual({ entries: [], total: 0 });
  });

  it('describes changed fields briefly', () => {
    expect(describeFields([])).toBe('Saved');
    expect(describeFields(['price'])).toBe('Price');
    expect(describeFields(['price', 'cost_price'])).toBe('Price and cost price');
    expect(describeFields(['price', 'cost_price', 'category_id', 'sku', 'name'])).toBe(
      'Price, cost price, category and 2 more',
    );
  });
});

describe('product tabs data', () => {
  it('sums stock per variant', () => {
    const map = onHandByVariant([
      { id: '1', product_variant_id: 'v1', quantity_on_hand: 3 },
      { id: '2', product_variant_id: 'v1', quantity_on_hand: 2 },
      { id: '3', quantity_on_hand: 4 },
    ]);
    expect(map.get('v1')).toBe(5);
    expect(map.get('')).toBe(4);
  });

  it('summarises purchases per supplier, latest price and weighted average', () => {
    const orders = new Map(
      [
        {
          id: 'o1',
          supplier_id: 's1',
          status: 'received',
          issued_at: '2026-10-01',
          currency: 'EGP',
        },
        { id: 'o2', supplier_id: 's1', status: 'sent', issued_at: '2026-11-01', currency: 'EGP' },
        { id: 'o3', supplier_id: 's2', status: 'cancelled', issued_at: '2026-11-05' },
      ].map((o) => [o.id, o]),
    );
    const rows = purchasesBySupplier(
      [
        { id: 'l1', purchase_order_id: 'o1', quantity: 10, unit_price: 5, received_quantity: 10 },
        { id: 'l2', purchase_order_id: 'o2', quantity: 30, unit_price: 6 },
        { id: 'l3', purchase_order_id: 'o3', quantity: 99, unit_price: 1 },
        { id: 'l4', purchase_order_id: 'missing', quantity: 1, unit_price: 1 },
      ],
      orders,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      supplierId: 's1',
      orders: 2,
      quantity: 40,
      received: 10,
      lastPrice: 6,
      lastOrdered: '2026-11-01',
      currency: 'EGP',
    });
    expect(rows[0]!.averagePrice).toBeCloseTo(5.75);
  });

  it('keeps purchases from one supplier in different currencies apart', () => {
    const orders = new Map(
      [
        {
          id: 'o1',
          supplier_id: 's1',
          status: 'received',
          issued_at: '2026-10-01',
          currency: 'EUR',
        },
        { id: 'o2', supplier_id: 's1', status: 'sent', issued_at: '2026-11-01', currency: 'USD' },
        { id: 'o3', supplier_id: 's1', status: 'sent', issued_at: '2026-11-02' },
      ].map((o) => [o.id, o]),
    );
    const rows = purchasesBySupplier(
      [
        { id: 'l1', purchase_order_id: 'o1', quantity: 10, unit_price: 5 },
        { id: 'l2', purchase_order_id: 'o2', quantity: 10, unit_price: 100 },
        { id: 'l3', purchase_order_id: 'o3', quantity: 10, unit_price: 50 },
      ],
      orders,
      'USD',
    );
    expect(rows).toHaveLength(2);
    expect(rows[0]).toMatchObject({ supplierId: 's1', currency: 'USD', orders: 2, lastPrice: 50 });
    expect(rows[0]!.averagePrice).toBeCloseTo(75);
    expect(rows[1]).toMatchObject({ supplierId: 's1', currency: 'EUR', orders: 1 });
    expect(rows[1]!.averagePrice).toBeCloseTo(5);
  });

  it('reads the tab from the URL', () => {
    expect(productTab('pricing')).toBe('pricing');
    expect(productTab('nope')).toBe('');
    expect(productTab(null)).toBe('');
  });

  it('maps stock health and margins to tones', () => {
    expect(healthChipTone('ok')).toBe('good');
    expect(healthChipTone('low')).toBe('warn');
    expect(healthChipTone('out')).toBe('bad');
    expect(marginTone(-2)).toBe('bad');
    expect(marginTone(0)).toBe('bad');
    expect(marginTone(14.9)).toBe('warn');
    expect(marginTone(15)).toBe('good');
    expect(formatMargin(23.456)).toBe('23.5%');
    expect(formatMargin(10)).toBe('10%');
  });

  it('reports a bulk update as a success only when every product took it', () => {
    const names = new Map([['p2', 'Linen shirt']]);
    expect(bulkUpdateToast({ updated: 3, total: 3 }, 3, names)).toEqual({
      message: 'Updated 3 products.',
      tone: 'success',
      updated: 3,
    });
    expect(bulkUpdateToast(undefined, 1, names)).toEqual({
      message: 'Updated 1 product.',
      tone: 'success',
      updated: 1,
    });
    expect(
      bulkUpdateToast(
        { updated: 2, total: 3, errors: ['product p2: category belongs to another company'] },
        3,
        names,
      ),
    ).toEqual({
      message: 'Updated 2 of 3 products. Linen shirt: category belongs to another company',
      tone: 'info',
      updated: 2,
    });
    expect(
      bulkUpdateToast({ updated: 0, total: 1, errors: ['product p9: locked'] }, 1, names),
    ).toEqual({ message: 'Updated 0 of 1 product. A product: locked', tone: 'error', updated: 0 });
  });

  it('reads the catalog status filter from the URL', () => {
    expect(catalogStatus('active')).toBe('active');
    expect(catalogStatus('inactive')).toBe('inactive');
    expect(catalogStatus('archived')).toBe('');
    expect(catalogStatus(null)).toBe('');
  });

  it('keeps a movement type filter only while it can still be picked', () => {
    const rows = [
      { movement_type: 'sale' },
      { movement_type: 'receipt' },
      { movement_type: 'sale' },
    ];
    expect(movementTypeFilter(rows, 'receipt')).toEqual({
      types: [
        ['sale', 2],
        ['receipt', 1],
      ],
      active: 'receipt',
    });
    expect(movementTypeFilter(rows, 'transfer').active).toBe('');
    expect(movementTypeFilter([{ movement_type: 'sale' }], 'receipt').active).toBe('');
    expect(movementTypeFilter([{ movement_type: 'sale' }], 'sale').active).toBe('');
    expect(movementTypeFilter([], 'sale')).toEqual({ types: [], active: '' });
  });

  it('reads a bulk tax rate, blank keeping each product rate', () => {
    expect(taxRateOf('')).toEqual({ rate: null, error: '' });
    expect(taxRateOf(' 15 ')).toEqual({ rate: 15, error: '' });
    expect(taxRateOf('0')).toEqual({ rate: 0, error: '' });
    expect(taxRateOf('120').error).toBe('Enter a rate from 0 to 100, or leave it blank.');
    expect(taxRateOf('-1').rate).toBeNull();
    expect(taxRateOf('abc').rate).toBeNull();
  });

  it('sorts movements by when or quantity, leaving other sorts alone', () => {
    const rows = [
      { id: 'a', moved_at: '2026-11-02T10:00:00Z', quantity: 5 },
      { id: 'b', created_at: '2026-11-03T09:00:00Z', quantity: -2 },
      { id: 'c', moved_at: '2026-11-01T08:00:00Z', quantity: 12 },
    ];
    const ids = (sort: string | undefined) => sortMovements(rows, sort).map((r) => r.id);
    expect(ids('-moved_at')).toEqual(['b', 'a', 'c']);
    expect(ids('moved_at')).toEqual(['c', 'a', 'b']);
    expect(ids('-quantity')).toEqual(['c', 'a', 'b']);
    expect(ids('warehouse_name')).toEqual(['a', 'b', 'c']);
    expect(ids(undefined)).toEqual(['a', 'b', 'c']);
  });
});
