import { describe, expect, it } from 'vitest';
import { formatPercent, rateNote, taxRecordPath } from './format';

describe('tax formatting helpers', () => {
  it('formats a rate in percent to at most three decimals', () => {
    expect(formatPercent(14)).toBe('14%');
    expect(formatPercent(0)).toBe('0%');
    expect(formatPercent(2.12549)).toMatch(/^2.125%$/);
  });

  it('links to a record of a tax screen', () => {
    expect(taxRecordPath('rates', 'a b')).toBe('/erp/tax/rates?record=a%20b');
    expect(taxRecordPath('zones', 'z1')).toBe('/erp/tax/zones?record=z1');
  });

  it('notes what sets a rate apart', () => {
    expect(rateNote({ compound: false, category: '', active: true })).toBeUndefined();
    expect(rateNote({ compound: true, category: 'food', active: false })).toBe(
      'Compound: also taxes the tax before it · Only food · Inactive',
    );
  });
});
