import { describe, expect, it } from 'vitest';
import {
  draftItems,
  itemsPayload,
  itemsSave,
  matchingItems,
  nextBreakQty,
  nextKey,
  priceFor,
  sameItems,
  type ItemDraft,
} from './priceListItems';

const row = (patch: Partial<ItemDraft>): ItemDraft => ({
  key: nextKey('r'),
  productId: 'p1',
  productName: 'Desk',
  sku: 'D-1',
  price: '100',
  minQty: '',
  tiers: [],
  ...patch,
});

describe('price list items', () => {
  it('reads items from raw_payload or the top level', () => {
    const fromPayload = draftItems({
      raw_payload: {
        code: 'R',
        items: [{ product_id: 'p1', price: 9, tiers: [{ min_quantity: 10, price: 8 }] }],
      },
    });
    expect(fromPayload).toHaveLength(1);
    expect(fromPayload[0]).toMatchObject({ productId: 'p1', price: '9' });
    expect(fromPayload[0]?.tiers[0]).toMatchObject({ minQty: '10', price: '8' });
    expect(draftItems({ items: [{ product_id: 'p2', price: 5 }] })[0]?.productId).toBe('p2');
    expect(draftItems({ raw_payload: '{"items":[{"product_id":"p3","price":1}]}' })).toHaveLength(
      1,
    );
  });

  it('refuses what the sales service refuses', () => {
    expect(itemsPayload([row({ productId: '' })])).toMatchObject({ ok: false, row: 0 });
    expect(itemsPayload([row({}), row({})])).toMatchObject({ ok: false, row: 1 });
    expect(itemsPayload([row({ price: '0' })])).toMatchObject({ ok: false });
    expect(itemsPayload([row({ minQty: '-1' })])).toMatchObject({ ok: false });
    expect(itemsPayload([row({ tiers: [{ key: 'a', minQty: '1.5', price: '9' }] })])).toMatchObject(
      { ok: false },
    );
    expect(
      itemsPayload([
        row({
          tiers: [
            { key: 'a', minQty: '5', price: '9' },
            { key: 'b', minQty: '5', price: '8' },
          ],
        }),
      ]),
    ).toMatchObject({ ok: false });
  });

  it('points a refusal at the field to fix', () => {
    expect(itemsPayload([row({ productId: '' })])).toMatchObject({ field: 'product' });
    expect(itemsPayload([row({ price: '' })])).toMatchObject({ field: 'price' });
    expect(itemsPayload([row({ minQty: '-1' })])).toMatchObject({ field: 'minQty' });
    expect(itemsPayload([row({ tiers: [{ key: 'b2', minQty: '0', price: '9' }] })])).toMatchObject({
      field: 'tier',
      tier: 'b2',
    });
  });

  it('tells an edited draft from one that saves the same items', () => {
    const stored = [row({ tiers: [{ key: 'a', minQty: '10', price: '90' }] })];
    const copy = stored.map((r) => ({ ...r, key: 'other', productName: 'Renamed' }));
    expect(sameItems(copy, stored)).toBe(true);
    expect(sameItems([{ ...copy[0]!, price: '101' }], stored)).toBe(false);
    expect(sameItems([{ ...copy[0]!, tiers: [] }], stored)).toBe(false);
    expect(sameItems([], stored)).toBe(false);
  });

  it('writes sorted breaks and keeps the rest of raw_payload', () => {
    const result = itemsPayload([
      row({
        minQty: '2',
        tiers: [
          { key: 'a', minQty: '20', price: '80' },
          { key: 'b', minQty: '10', price: '90' },
        ],
      }),
    ]);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.items[0]).toMatchObject({
      min_quantity: 2,
      price: 100,
      tiers: [{ min_quantity: 10 }, { min_quantity: 20 }],
    });
    expect(itemsSave({ raw_payload: { code: 'R', items: [] } }, result.items)).toEqual({
      raw_payload: { code: 'R', items: result.items },
    });
    expect(itemsSave({ items: [{ product_id: 'x' }] }, result.items)).toEqual({
      items: result.items,
    });
  });

  it('round trips variant identity and metadata, including fractional breaks from older lists', () => {
    const variant = {
      product_id: 'p1',
      variant_id: 'v1',
      variant_name: 'Blue',
      price: 5,
      notes: 'Wholesale',
      tiers: [{ min_quantity: 1.5, price: 4, note: 'Box' }],
    };
    const rows = draftItems({ items: [{ product_id: 'p1', price: 10 }, variant] });
    expect(itemsPayload(rows)).toMatchObject({ ok: true, items: [{ price: 10 }, variant] });
    expect(itemsPayload([...rows, rows[1]!])).toMatchObject({ ok: false, row: 2 });
    expect(matchingItems(rows, undefined, 'blue')).toHaveLength(1);
    expect(sameItems(rows, [{ ...rows[0]!, variantId: 'v2' }, rows[1]!])).toBe(false);
  });

  it('uses the row minimum as a break and starts the next break above it', () => {
    const item = row({ price: '10', minQty: '25', tiers: [{ key: 'a', minQty: '5', price: '9' }] });
    expect(priceFor(item, 20)).toBe(9);
    expect(priceFor(item, 25)).toBe(10);
    expect(nextBreakQty(item.tiers, item.minQty)).toBe(30);
    expect(priceFor(item, Infinity)).toBeNull();
  });

  it('prices a quantity by the largest break it reaches', () => {
    const r = row({
      tiers: [
        { key: 'a', minQty: '10', price: '90' },
        { key: 'b', minQty: '50', price: '75' },
      ],
    });
    expect(priceFor(r, 1)).toBe(100);
    expect(priceFor(r, 10)).toBe(90);
    expect(priceFor(r, 60)).toBe(75);
  });

  it('holds the list price back below the row minimum quantity, as the server does', () => {
    const r = row({ price: '8', minQty: '10', tiers: [{ key: 't', minQty: '20', price: '7' }] });
    expect(priceFor(r, 1)).toBeNull();
    expect(priceFor(r, 10)).toBe(8);
    expect(priceFor(r, 20)).toBe(7);
  });

  it('leaves a break without a quantity out of the price, as a save refuses it', () => {
    const r = row({ price: '10', tiers: [{ key: 't1', minQty: '', price: '8' }] });
    expect(priceFor(r, 1)).toBe(10);
    expect(priceFor(r, 50)).toBe(10);
    expect(priceFor(row({ price: '10', tiers: [{ key: 't1', minQty: '0', price: '8' }] }), 1)).toBe(
      10,
    );
  });

  it('proposes a new break above the highest one, never at a quantity already used', () => {
    const tiers = (...quantities: string[]) => quantities.map((minQty) => ({ minQty }));
    expect(nextBreakQty([])).toBe(10);
    expect(nextBreakQty(tiers('10'))).toBe(20);
    expect(nextBreakQty(tiers('20', '30'))).toBe(40);
    expect(nextBreakQty(tiers('30', '5'))).toBe(40);
    expect(nextBreakQty(tiers('25'))).toBe(30);
    expect(nextBreakQty(tiers('', 'lots'))).toBe(10);
  });

  it('finds rows by listed or catalog name and SKU, keeping each row’s index', () => {
    const desk = row({ productId: 'p1', productName: 'Desk', sku: 'D-1' });
    const lamp = row({ productId: 'p2', productName: '', sku: '' });
    const catalog = new Map([['p2', { name: 'Floor lamp', sku: 'L-9' }]]);
    expect(matchingItems([desk, lamp], catalog, '')).toEqual([
      { row: desk, index: 0 },
      { row: lamp, index: 1 },
    ]);
    expect(matchingItems([desk, lamp], catalog, 'lamp')).toEqual([{ row: lamp, index: 1 }]);
    expect(matchingItems([desk, lamp], catalog, 'd-1')).toEqual([{ row: desk, index: 0 }]);
    expect(matchingItems([desk, lamp], undefined, 'lamp')).toEqual([]);
  });

  it('preserves variant_name in itemsPayload for saved variant rows', () => {
    const result = itemsPayload([
      row({ variantId: 'v1', variantName: 'Large · Blue', productName: 'Shirt' }),
    ]);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.items[0]).toMatchObject({
      product_id: 'p1',
      variant_id: 'v1',
      variant_name: 'Large · Blue',
      product_name: 'Shirt',
    });
  });
});
