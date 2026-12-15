import { describe, expect, it } from 'vitest';
import { checkRows, rowsFromValue, type RowDraft } from '@erp/kit/rows';
import type { ErpEntityField } from '@erp/kit/entity';
import { BENEFIT_ROWS } from './benefitRows';

const field: ErpEntityField = {
  key: 'benefits',
  label: 'Benefits',
  type: 'json',
  rows: BENEFIT_ROWS,
};
const saved = (rows: readonly RowDraft[]) => checkRows(field, rows).value;

describe('membership benefits', () => {
  it('loads a list of text and saves it back unchanged', () => {
    const stored = ['Free delivery', 'Early access to sales'];
    const rows = rowsFromValue(field, stored);
    expect(rows.map((r) => r['benefit'])).toEqual(stored);
    expect(saved(rows)).toEqual(stored);
  });

  it('keeps a stored object as it is unless its text changes', () => {
    const perk = { name: 'Lounge access', visits: 4 };
    const rows = rowsFromValue(field, [perk, 7]);
    expect(rows.map((r) => r['benefit'])).toEqual(['Lounge access', '7']);
    expect(saved(rows)).toEqual([perk, '7']);
    const renamed = rows.map((r, i) => (i === 0 ? { ...r, benefit: 'Lounge pass' } : r));
    expect(saved(renamed)).toEqual(['Lounge pass', '7']);
  });

  it('trims text and asks to fill in or remove an empty benefit', () => {
    expect(saved([{ benefit: '  Free gift wrap ' }])).toEqual(['Free gift wrap']);
    expect(checkRows(field, [{ benefit: '' }]).message).toBe(
      'Benefit 1: fill this in or remove it.',
    );
    expect(saved(rowsFromValue(field, null))).toEqual([]);
  });
});
