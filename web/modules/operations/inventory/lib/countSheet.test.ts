import { describe, expect, it } from 'vitest';
import {
  buildCountItems,
  codeIndex,
  countLines,
  fillBlankCounts,
  filterCountLines,
  isCountType,
  parseCounted,
  summarizeCount,
  variance,
} from './countSheet';

const stock = [
  { product_id: 'p1', quantity_on_hand: 10, uom: 'pcs' },
  { product_id: 'p2', variant_id: 'v1', quantity_on_hand: 4 },
  { product_id: 'p2', variant_id: 'v1', quantity_on_hand: 1.5 },
  { product_id: 'p2', variant_id: 'v2', quantity_on_hand: 0 },
  { product_id: '', quantity_on_hand: 9 },
];

describe('count sheet', () => {
  it('lists one line per product and variant, summing repeats', () => {
    const lines = countLines(stock);
    expect(lines.map((l) => [l.key, l.expected, l.unit])).toEqual([
      ['p1|', 10, 'pcs'],
      ['p2|v1', 5.5, ''],
      ['p2|v2', 0, ''],
    ]);
  });

  it('reads counts: blank, a quantity, or not a quantity', () => {
    expect(parseCounted('')).toBeUndefined();
    expect(parseCounted('  ')).toBeUndefined();
    expect(parseCounted('7')).toBe(7);
    expect(parseCounted('2,5')).toBe(2.5);
    expect(parseCounted('0.12345')).toBeNull();
    expect(parseCounted('-1')).toBeNull();
    expect(parseCounted('abc')).toBeNull();
    // "1,000" is a thousand where commas group thousands, one where they mark decimals.
    expect(parseCounted('1,000', '.')).toBe(1000);
    expect(parseCounted('12,500.5', '.')).toBe(12500.5);
    expect(parseCounted('2,5', '.')).toBe(2.5);
    expect(parseCounted('0,125', '.')).toBe(0.125);
    expect(parseCounted('1,000', ',')).toBe(1);
    expect(variance(5.5, 5.4)).toBe(-0.1);
    expect(isCountType('cycle_count')).toBe(true);
    expect(isCountType('weekly')).toBe(false);
  });

  it('summarises counted lines, differences and units over and short', () => {
    const lines = countLines(stock);
    const summary = summarizeCount(lines, { 'p1|': '8', 'p2|v1': '6', 'p2|v2': 'x' });
    expect(summary).toEqual({
      lines: 3,
      counted: 2,
      invalid: 1,
      differences: 2,
      unitsOver: 0.5,
      unitsShort: 2,
    });
  });

  it('filters by view and search', () => {
    const lines = countLines(stock);
    const entries = { 'p1|': '10', 'p2|v1': '3' };
    const label = (l: { productId: string }) => (l.productId === 'p1' ? 'Mug MUG-1' : 'Tee');
    expect(filterCountLines(lines, entries, 'uncounted', '', label).map((l) => l.key)).toEqual([
      'p2|v2',
    ]);
    expect(filterCountLines(lines, entries, 'differences', '', label).map((l) => l.key)).toEqual([
      'p2|v1',
    ]);
    expect(filterCountLines(lines, entries, '', 'mug', label).map((l) => l.key)).toEqual(['p1|']);
  });

  it('builds the lines to post for each kind of count', () => {
    const lines = countLines(stock);
    expect(buildCountItems(lines, { 'p1|': '10', 'p2|v1': '3' }, 'full_count')).toEqual({
      error: 'A full count counts every line: enter 0 for what is not on the shelf.',
      key: 'p2|v2',
    });
    expect(buildCountItems(lines, { 'p1|': '10', 'p2|v1': '3' }, 'cycle_count')).toEqual({
      items: [
        { product_id: 'p1', counted_quantity: 10 },
        { product_id: 'p2', product_variant_id: 'v1', counted_quantity: 3 },
      ],
    });
    expect(buildCountItems(lines, { 'p1|': '-2' }, 'spot_check')).toMatchObject({ key: 'p1|' });
    expect(buildCountItems(lines, {}, 'spot_check')).toEqual({ error: 'Count at least one line.' });
  });

  it('fills blank lines from the books, leaving the ones held below zero to be counted', () => {
    const [bolt, nut] = countLines([
      { product_id: 'p1', quantity_on_hand: 2.5 },
      { product_id: 'p2', quantity_on_hand: -3 },
    ]);
    const filled = fillBlankCounts([bolt!, nut!], { [bolt!.key]: ' ' });
    expect(filled).toEqual({ entries: { [bolt!.key]: '2.5' }, left: 1 });
    expect(summarizeCount([bolt!, nut!], filled.entries).invalid).toBe(0);
    expect(fillBlankCounts([bolt!], { [bolt!.key]: '7' }).entries).toEqual({ [bolt!.key]: '7' });
  });

  it('finds a line by any of its codes, ignoring case', () => {
    const box = { name: 'Case', units: 12, barcode: 'CASE-1' };
    const index = codeIndex(
      new Map([
        ['p1|', { codes: ['ABC-1', 'sku-1'], packs: [box] }],
        ['p2|v1', { codes: ['abc-2'] }],
      ]),
    );
    expect(index.get('abc-1')).toEqual({ key: 'p1|', pack: null });
    expect(index.get('sku-1')).toEqual({ key: 'p1|', pack: null });
    expect(index.get('abc-2')).toEqual({ key: 'p2|v1', pack: null });
    expect(index.get('case-1')).toEqual({ key: 'p1|', pack: box });
    expect(index.has('ABC-1')).toBe(false);
    expect(codeIndex(undefined).size).toBe(0);
  });
});

describe('buildCountItems counted_at', () => {
  it('sends when each entered line was counted and leaves the rest to the sheet time', () => {
    const lines = countLines(stock);
    const built = buildCountItems(lines, { 'p1|': '9', 'p2|v1': '5' }, 'cycle_count', {
      'p1|': '2026-12-09T11:00:00.000Z',
    });
    expect(built).toEqual({
      items: [
        { product_id: 'p1', counted_quantity: 9, counted_at: '2026-12-09T11:00:00.000Z' },
        { product_id: 'p2', product_variant_id: 'v1', counted_quantity: 5 },
      ],
    });
  });
});
