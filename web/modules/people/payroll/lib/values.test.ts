import { describe, expect, it } from 'vitest';
import { matchesQuery, num, text } from './values';

describe('payroll values', () => {
  it('reads numbers from numbers and numeric strings only', () => {
    expect(num(12.5)).toBe(12.5);
    expect(num('40')).toBe(40);
    expect(num('abc')).toBe(0);
    expect(num(true)).toBe(0);
    expect(num(Number.NaN)).toBe(0);
  });

  it('trims strings and blanks anything else', () => {
    expect(text('  PR-0004 ')).toBe('PR-0004');
    expect(text(4)).toBe('');
  });

  it('matches a query anywhere in the value, ignoring case', () => {
    expect(matchesQuery('Amira Hassan', 'hass')).toBe(true);
    expect(matchesQuery('Amira Hassan', '  ')).toBe(true);
    expect(matchesQuery('Amira Hassan', 'bo')).toBe(false);
  });
});
