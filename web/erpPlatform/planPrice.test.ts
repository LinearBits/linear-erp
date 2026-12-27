import { describe, expect, it } from 'vitest';
import { priceMinor, priceText } from './planPrice';

describe('plan prices', () => {
  it.each([
    [1999, 'usd', '19.99'],
    [5, 'USD', '0.05'],
    [0, 'usd', '0.00'],
    [1250, 'JPY', '1250'],
    [1250, 'KWD', '1.250'],
    [9007199254740991, 'usd', '90071992547409.91'],
  ])('writes %i %s as %s and reads it back unchanged', (minor, currency, text) => {
    expect(priceText(minor, currency)).toBe(text);
    expect(priceMinor(text, currency)).toBe(minor);
  });

  it('reads short amounts and refuses what the currency cannot hold', () => {
    expect(priceMinor('12', 'usd')).toBe(1200);
    expect(priceMinor('12.5', 'usd')).toBe(1250);
    expect(priceMinor(' 12. ', 'usd')).toBe(1200);
    for (const text of ['', '-1', '1,200', '12.345', '1e3', '99999999999999999'])
      expect(priceMinor(text, 'usd')).toBeNull();
    expect(priceMinor('12.5', 'jpy')).toBeNull();
  });
});
