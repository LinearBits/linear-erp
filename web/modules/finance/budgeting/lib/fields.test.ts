import { describe, expect, it } from 'vitest';
import { matchesQuery, numberOf, textOf } from './fields';

describe('budgeting field readers', () => {
  it('reads text and numbers loosely', () => {
    expect(textOf('  Rent ')).toBe('Rent');
    expect(textOf(42)).toBe('');
    expect(textOf(null)).toBe('');
    expect(numberOf('12.5')).toBe(12.5);
    expect(numberOf(7)).toBe(7);
    expect(numberOf('abc')).toBe(0);
    expect(numberOf(Number.POSITIVE_INFINITY)).toBe(0);
    expect(numberOf(undefined)).toBe(0);
  });

  it('matches a query in any of the texts, ignoring case and spaces', () => {
    expect(matchesQuery('', 'Rent')).toBe(true);
    expect(matchesQuery('   ', 'Rent')).toBe(true);
    expect(matchesQuery(' rent', '6100 Rent')).toBe(true);
    expect(matchesQuery('6100', 'Office', '6100 Rent')).toBe(true);
    expect(matchesQuery('ads', 'Office', '6100 Rent')).toBe(false);
  });
});
