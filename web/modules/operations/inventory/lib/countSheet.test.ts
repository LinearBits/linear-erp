import { describe, expect, it } from 'vitest';
import {
  codeIndex,
  fillBlankCounts,
  filterCountLines,
  isCountType,
  lineKey,
  parseCounted,
  summarizeCount,
  variance,
} from './countSheet';

const line = (productId: string, variantId: string, expected: number) => ({
  key: lineKey(productId, variantId),
  productId,
  variantId,
  expected,
  unit: '',
});
const lines = [line('p1', '', 10), line('p2', 'v1', 5.5), line('p2', 'v2', 0)];

describe('count sheet', () => {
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

  it('summarizes counted lines, differences and units over and short', () => {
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

  it('fills blank lines from the books, leaving the ones held below zero to be counted', () => {
    const [bolt, nut] = [line('p1', '', 2.5), line('p2', '', -3)];
    const filled = fillBlankCounts([bolt, nut], { [bolt.key]: ' ' });
    expect(filled).toEqual({ entries: { [bolt.key]: '2.5' }, left: 1 });
    expect(summarizeCount([bolt, nut], filled.entries).invalid).toBe(0);
    expect(fillBlankCounts([bolt], { [bolt.key]: '7' }).entries).toEqual({ [bolt.key]: '7' });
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

  it('rejects ambiguous scan codes and keeps repeated aliases for the same item usable', () => {
    const index = codeIndex(
      new Map([
        [
          'p1|',
          { codes: ['sku', 'SKU', 'ABC'], packs: [{ name: 'Pack', units: 2, barcode: 'ABC' }] },
        ],
        ['p2|', { codes: [' abc '] }],
      ]),
    );
    expect(index.get('sku')).toEqual({ key: 'p1|', pack: null });
    expect(index.get('abc')).toBeNull();
  });
});
