import { describe, expect, it } from 'vitest';
import { checkRows, rowsFromValue, type RowDraft } from '@erp/kit/rows';
import type { ErpEntityField } from '@erp/kit/entity';
import { SPEND_TIER_ROWS } from './tierRows';

const field: ErpEntityField = {
  key: 'tiers',
  label: 'Spend tiers',
  type: 'json',
  rows: SPEND_TIER_ROWS,
};
const save = (rows: readonly RowDraft[]) => checkRows(field, rows);

describe('promotion spend tiers', () => {
  it('loads tiers as the service stores them and saves the same shape', () => {
    const stored = [
      { min_amount: 100, percentage: 5 },
      { min_amount: 500, percentage: 12.5 },
    ];
    const rows = rowsFromValue(field, stored);
    expect(rows).toEqual([
      { min_amount: '100', percentage: '5' },
      { min_amount: '500', percentage: '12.5' },
    ]);
    expect(save(rows).value).toEqual(stored);
  });

  it('reads tiers stored as JSON text with numbers as text, and drops keys the service ignores', () => {
    const rows = rowsFromValue(field, '[{"min_amount":"0","percentage":"3","label":"Starter"}]');
    expect(save(rows).value).toEqual([{ min_amount: 0, percentage: 3 }]);
  });

  it('checks a tier the way the service does', () => {
    const one = (min: string, pct: string) => [{ min_amount: min, percentage: pct }];
    expect(save(one('-1', '5')).message).toBe('Tier 1: spend from must be 0 or more.');
    expect(save(one('10', '0')).message).toBe(
      'Tier 1: percent off must be above 0 and at most 100.',
    );
    expect(save(one('10', '100.5')).rows[0]?.row).toBe(
      'Percent off must be above 0 and at most 100.',
    );
    const twice = [...one('100', '5'), ...one('100.0', '10')];
    expect(save(twice).rows.map((r) => r?.row)).toEqual([
      'Another tier starts at this spend. Change one of them.',
      'Another tier starts at this spend. Change one of them.',
    ]);
    expect(save([]).value).toEqual([]);
  });
});
