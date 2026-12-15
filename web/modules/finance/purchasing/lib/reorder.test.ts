import { describe, expect, it } from 'vitest';
import {
  orderDay,
  buildSuggestions,
  draftLines,
  groupBySupplier,
  hasEdits,
  incomingByItem,
  isCovered,
  linesTotal,
  orderQuantity,
  visibleGroups,
  type Suggestion,
} from './reorder';

describe('reorder suggestions', () => {
  it('sizes an order from the reorder quantity, max stock, or twice the level, less what is coming', () => {
    const base = { onHand: 2, threshold: 10, onOrder: 0, reorderQuantity: 0, maxStock: 0 };
    expect(orderQuantity({ ...base, reorderQuantity: 24 })).toBe(24);
    expect(orderQuantity({ ...base, onHand: -20, reorderQuantity: 24 })).toBe(30);
    expect(orderQuantity({ ...base, maxStock: 50 })).toBe(48);
    expect(orderQuantity(base)).toBe(18);
    expect(orderQuantity({ ...base, onOrder: 5 })).toBe(13);
    expect(orderQuantity({ ...base, onOrder: 40 })).toBe(0);
    expect(orderQuantity({ ...base, threshold: 0.5, onHand: 0.2 })).toBe(1);
  });

  it('counts only what open orders still bring', () => {
    const incoming = incomingByItem(
      [
        { id: 'l1', purchase_order_id: 'o1', product_id: 'p1', quantity: 10, received_quantity: 4 },
        { id: 'l2', purchase_order_id: 'o2', product_id: 'p1', quantity: 99 },
        {
          id: 'l3',
          purchase_order_id: 'o1',
          product_id: 'p2',
          product_variant_id: 'v1',
          quantity: 3,
        },
      ],
      new Set(['o1']),
    );
    expect(incoming.get('p1|')).toBe(6);
    expect(incoming.get('p2|v1')).toBe(3);
  });

  it('builds suggestions and groups them by usual supplier', () => {
    const products = new Map([
      [
        'p1',
        { id: 'p1', supplier_id: 's1', cost_price: 4, reorder_quantity: 12, lead_time_days: 5 },
      ],
      ['p2', { id: 'p2', supplier_id: '', cost_price: 7 }],
      ['p3', { id: 'p3', supplier_id: 's1', cost_price: 1 }],
    ]);
    const variants = new Map([['v1', { id: 'v1', cost_price: 8, reorder_quantity: 6 }]]);
    const list = buildSuggestions(
      [
        { product_id: 'p1', name: 'Mug', sku: 'MUG', on_hand: 1, threshold: 5 },
        {
          product_id: 'p2',
          variant_id: 'v1',
          name: 'Tee',
          variant_name: 'M',
          sku: 'T-M',
          on_hand: 0,
          threshold: 2,
        },
        { product_id: 'p3', name: 'Pen', sku: 'PEN', on_hand: 0, threshold: 50 },
      ],
      products,
      variants,
      new Map([['p1|', 2]]),
    );
    expect(list.map((s) => [s.key, s.quantity, s.unitCost, s.supplierId])).toEqual([
      ['p1|', 10, 4, 's1'],
      ['p2|v1', 6, 8, ''],
      ['p3|', 100, 1, 's1'],
    ]);
    const groups = groupBySupplier(list);
    expect(groups.map((g) => [g.supplierId, g.suggestions.map((s) => s.productId)])).toEqual([
      ['s1', ['p3', 'p1']],
      ['', ['p2']],
    ]);
  });

  it('drafts lines for the picked items, with edited quantities and costs', () => {
    const list = buildSuggestions(
      [
        { product_id: 'p1', name: 'Mug', sku: 'MUG', on_hand: 1, threshold: 5 },
        {
          product_id: 'p2',
          variant_id: 'v1',
          name: 'Tee',
          variant_name: 'M',
          sku: '',
          on_hand: 0,
          threshold: 2,
        },
      ],
      new Map([['p1', { id: 'p1', cost_price: 4 }]]),
      new Map(),
      new Map(),
    );
    const withLeadTimes = list.map((s, i) => ({ ...s, leadTimeDays: i === 0 ? 3 : 7 }));
    expect(
      draftLines(withLeadTimes, new Set(['p1|', 'p2|v1']), { 'p2|v1': '0' }, {}).leadTimeDays,
    ).toBe(3);
    expect(draftLines(withLeadTimes, new Set(['p1|']), {}, {}).leadTimeDays).toBe(3);
    expect(
      draftLines(list, new Set(['p1|', 'p2|v1']), { 'p2|v1': '0' }, { 'p1|': '3.5' }).lines,
    ).toEqual([{ product_id: 'p1', description: 'Mug', quantity: 9, unit_price: 3.5 }]);
    expect(draftLines(list, new Set(['p2|v1']), {}, {}).lines).toEqual([
      {
        product_id: 'p2',
        product_variant_id: 'v1',
        description: 'Tee · M',
        quantity: 4,
        unit_price: 0,
      },
    ]);
  });
});

describe('reorder view', () => {
  const item = (key: string, onOrder: number, quantity: number, supplierId = 's1'): Suggestion => ({
    key,
    productId: key,
    variantId: '',
    name: key,
    variantName: '',
    sku: '',
    onHand: 0,
    threshold: 5,
    onOrder,
    quantity,
    unitCost: 1,
    supplierId,
    leadTimeDays: 0,
  });

  it('spots items open orders already cover', () => {
    expect(isCovered(item('a', 10, 0))).toBe(true);
    expect(isCovered(item('a', 2, 3))).toBe(false);
    expect(isCovered(item('a', 0, 0))).toBe(false);
  });

  it('hides covered rows and the groups they empty', () => {
    const groups = [
      { supplierId: 's1', suggestions: [item('a', 10, 0), item('b', 0, 4)] },
      { supplierId: 's2', suggestions: [item('c', 6, 0, 's2')] },
    ];
    expect(visibleGroups(groups, true).map(({ rows }) => rows.map((r) => r.key))).toEqual([
      ['a', 'b'],
      ['c'],
    ]);
    expect(
      visibleGroups(groups, false).map(({ group, rows }) => [
        group.supplierId,
        rows.map((r) => r.key),
      ]),
    ).toEqual([['s1', ['b']]]);
  });

  it('notices edits to lines not drafted yet', () => {
    const list = [item('a', 0, 4), item('b', 0, 2, 's2')];
    const none = new Set<string>();
    expect(hasEdits(list, none, {}, {}, none)).toBe(false);
    expect(hasEdits(list, none, { a: '4' }, { b: '1' }, none)).toBe(false);
    expect(hasEdits(list, none, { a: '6' }, {}, none)).toBe(true);
    expect(hasEdits(list, none, {}, { b: '1.5' }, none)).toBe(true);
    expect(hasEdits(list, new Set(['a']), {}, {}, none)).toBe(true);
    expect(hasEdits(list, none, { a: '6' }, {}, new Set(['s1']))).toBe(false);
    expect(hasEdits([item('c', 9, 0)], new Set(['c']), {}, {}, none)).toBe(false);
  });

  it('totals the drafted lines', () => {
    expect(
      linesTotal([
        { product_id: 'p1', description: 'Mug', quantity: 3, unit_price: 2.5 },
        { product_id: 'p2', description: 'Tee', quantity: 2, unit_price: 4 },
      ]),
    ).toBe(15.5);
    expect(linesTotal([])).toBe(0);
  });
});

it('dates reorders in the company timezone with the same UTC fallback as purchasing', () => {
  const now = new Date('2026-01-10T23:30:00Z');
  expect(orderDay(now, 'Africa/Cairo')).toBe('2026-01-11');
  expect(orderDay(now, 'America/Chicago')).toBe('2026-01-10');
  expect(orderDay(now, 'invalid')).toBe('2026-01-10');
});
