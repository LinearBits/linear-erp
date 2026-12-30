import { describe, expect, it } from 'vitest';
import {
  currenciesOf,
  decimalPlacesOf,
  rateAgeDays,
  rateOn,
  ratePairs,
  readRates,
} from './fxRates';

const RATES = readRates([
  { id: '1', from_currency: 'usd', to_currency: 'EGP', rate: 48, effective_date: '2026-09-01' },
  {
    id: '2',
    from_currency: 'USD',
    to_currency: 'EGP',
    rate: '50',
    effective_date: '2026-11-01T00:00:00Z',
  },
  { id: '3', from_currency: 'USD', to_currency: 'EGP', rate: 49, effective_date: '2026-10-01' },
  { id: '4', from_currency: 'EUR', to_currency: 'EGP', rate: 54, effective_date: '2026-11-20' },
  { id: 'bad', from_currency: 'GBP', to_currency: 'EGP', rate: 0, effective_date: '2026-11-20' },
]);

describe('exchange rates', () => {
  it('reads usable rates only', () => {
    expect(RATES.map((r) => r.id)).toEqual(['1', '2', '3', '4']);
    expect(RATES[0]?.from).toBe('USD');
  });

  it('ignores invalid effective dates and resolves same-day rates consistently', () => {
    const rates = readRates(
      ['b', 'a', 'bad'].map((id, index) => ({
        id,
        from_currency: 'EUR',
        to_currency: 'USD',
        rate: 2 + index,
        effective_date: id === 'bad' ? '2026-02-30' : '2026-02-01',
      })),
    );
    expect(rates).toHaveLength(2);
    expect(rateOn(rates, 'EUR', 'USD', '2026-02-02')?.rate).toBe(ratePairs(rates)[0]?.latest.rate);
  });

  it('groups pairs with their history and latest move', () => {
    const pairs = ratePairs(RATES);
    expect(pairs.map((p) => p.key)).toEqual(['EUR-EGP', 'USD-EGP']);
    const usd = pairs[1]!;
    expect(usd.history.map((r) => r.rate)).toEqual([48, 49, 50]);
    expect(usd.latest.rate).toBe(50);
    expect(usd.change).toBeCloseTo((1 / 49) * 100);
    expect(pairs[0]?.change).toBeNull();
  });

  it('finds the rate in force on a day, or the inverse of the reverse pair', () => {
    expect(rateOn(RATES, 'USD', 'EGP', '2026-10-15')).toEqual({
      rate: 49,
      date: '2026-10-01',
      inverse: false,
    });
    expect(rateOn(RATES, 'USD', 'EGP', '2026-08-01')).toBeNull();
    expect(rateOn(RATES, 'EGP', 'EUR', '2026-11-28')).toEqual({
      rate: 1 / 54,
      date: '2026-11-20',
      inverse: true,
    });
    expect(rateOn(RATES, 'EGP', 'EGP', '2026-11-28')?.rate).toBe(1);
  });

  it('ages rates and lists the currencies in use', () => {
    expect(rateAgeDays('2026-11-01', '2026-11-28')).toBe(27);
    expect(currenciesOf(RATES, 'sar')).toEqual(['EGP', 'EUR', 'SAR', 'USD']);
  });

  it('reads decimal places, keeping 0 and falling back to 2', () => {
    expect(decimalPlacesOf('0')).toBe(0);
    expect(decimalPlacesOf(' 3 ')).toBe(3);
    expect(decimalPlacesOf('9')).toBe(6);
    expect(decimalPlacesOf('-1')).toBe(0);
    expect(decimalPlacesOf('2.7')).toBe(2);
    expect(decimalPlacesOf('')).toBe(2);
    expect(decimalPlacesOf('abc')).toBe(2);
  });
});
