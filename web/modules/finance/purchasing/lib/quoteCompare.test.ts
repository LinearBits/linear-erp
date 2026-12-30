import { describe, expect, it } from 'vitest';
import {
  compareQuotes,
  invitedSuppliers,
  quotationItems,
  quotePrices,
  rfqLines,
  waitingSuppliers,
} from './quoteCompare';

const rfq = {
  id: 'r1',
  supplier_ids: ['s1', 's2', 's2', 's3'],
  items: [
    { product_id: 'p1', quantity: 10 },
    { product_id: 'p2', product_variant_id: 'v1', quantity: 4, description: 'Tee M' },
    { product_id: '', quantity: 1 },
  ],
};
const quotes = [
  {
    id: 'q1',
    lead_time_days: 7,
    valid_until: '2026-12-31',
    items: [
      { product_id: 'p1', unit_price: 2 },
      { product_id: 'p2', product_variant_id: 'v1', unit_price: 10 },
    ],
  },
  {
    id: 'q2',
    lead_time_days: 3,
    valid_until: '2026-11-01',
    items: [
      { product_id: 'p1', unit_price: 1.5 },
      { product_id: 'p2', product_variant_id: 'v1', unit_price: 12 },
    ],
  },
  { id: 'q3', items: JSON.stringify([{ product_id: 'p1', unit_price: 1 }]) },
];

describe('quote comparison', () => {
  it('reads RFQ lines and invited suppliers', () => {
    expect(rfqLines(rfq).map((l) => [l.key, l.quantity])).toEqual([
      ['p1|', 10],
      ['p2|v1', 4],
    ]);
    expect(invitedSuppliers(rfq)).toEqual(['s1', 's2', 's3']);
    expect(invitedSuppliers({ id: 'x', supplier_ids: '["a"]' })).toEqual(['a']);
    expect(quotePrices(quotes[2]!).get('p1|')).toBe(1);
    expect(
      waitingSuppliers(invitedSuppliers(rfq), [
        { id: 'q1', supplier_id: 's2' },
        { id: 'q2', supplier_id: 's9' },
      ]),
    ).toEqual(['s1', 's3']);
  });

  it('finds the cheapest per line and overall, the fastest, and the saving', () => {
    const c = compareQuotes(rfqLines(rfq), quotes, '2026-11-28');
    expect(c.bestPrice.get('p1|')).toBe(1);
    expect(c.bestPrice.get('p2|v1')).toBe(10);
    const [q1, q2, q3] = c.columns;
    expect([q1!.total, q2!.total, q3!.total]).toEqual([60, 63, 10]);
    expect([q1!.priced, q3!.priced]).toEqual([2, 1]);
    expect(q2!.expired).toBe(true);
    expect(q1!.cheapestLines).toBe(1);
    // q3 prices one line only, so it cannot be the cheapest overall; q2 has
    // expired, so it is neither the fastest nor counted in the saving.
    expect(c.cheapestId).toBe('q1');
    expect(c.fastestId).toBe('');
    expect(c.saving).toBe(0);
    const before = compareQuotes(rfqLines(rfq), quotes, '2026-10-01');
    expect(before.fastestId).toBe('q2');
    expect(before.saving).toBe(3);
  });

  it('ranks on the server’s total, which rounds each line as the order will', () => {
    const stated = quotes.map((q) => (q.id === 'q1' ? { ...q, total_amount: 64 } : q));
    const c = compareQuotes(rfqLines(rfq), stated, '2026-10-01');
    expect(c.columns[0]!.total).toBe(64);
    expect(c.cheapestId).toBe('q2');
  });

  it('excludes rejected, expired and missing prices while preserving a genuine zero', () => {
    const lines = rfqLines(rfq);
    const expired = {
      ...quotes[1]!,
      id: 'expired',
      items: [{ product_id: 'p1', unit_price: 0.01 }],
    };
    const rejected = { ...quotes[0]!, id: 'rejected', status: 'rejected', total_amount: 1 };
    const missing = {
      id: 'missing',
      items: [
        { product_id: 'p1', unit_price: null },
        { product_id: 'p2', product_variant_id: 'v1', unit_price: ' ' },
      ],
    };
    const free = {
      ...quotes[0]!,
      id: 'free',
      total_amount: 0,
      items: [
        { product_id: 'p1', unit_price: 0 },
        { product_id: 'p2', product_variant_id: 'v1', unit_price: '0' },
      ],
    };
    const result = compareQuotes(lines, [expired, rejected, missing, quotes[0]!], '2026-11-28');
    expect(result.bestPrice.get('p1|')).toBe(2);
    expect(result.columns.map((col) => col.cheapestLines)).toEqual([0, 0, 0, 2]);
    expect(result.cheapestId).toBe('q1');
    expect(result.fastestId).toBe('');
    expect(compareQuotes(lines, [free, quotes[0]!], '2026-11-28').cheapestId).toBe('free');
  });

  it('builds a new quotation’s items or names the line without a price', () => {
    const lines = rfqLines(rfq);
    expect(quotationItems(lines, { 'p1|': '2', 'p2|v1': '' })).toEqual({ missing: 'p2|v1' });
    expect(quotationItems(lines, { 'p1|': '2', 'p2|v1': '9.5' })).toEqual({
      items: [
        { product_id: 'p1', unit_price: 2 },
        { product_id: 'p2', product_variant_id: 'v1', unit_price: 9.5 },
      ],
    });
  });
});
