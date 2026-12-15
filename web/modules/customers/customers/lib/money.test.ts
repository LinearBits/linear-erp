import { describe, expect, it } from 'vitest';
import { formatMoney } from '@erp/kit/format';
import { addMoney, companyRate, formatMoneyMix, roundMoney, sumMoney } from './money';

const total = (row: Readonly<Record<string, unknown>>) => Number(row['total']);

describe('money across currencies', () => {
  it('rounds to the currency’s own decimals', () => {
    expect(roundMoney(12.3456, 'KWD')).toBe(12.346);
    expect(roundMoney(12.3456, 'USD')).toBe(12.35);
    expect(roundMoney(1.005, 'USD')).toBe(1.01);
    expect(roundMoney(1234.5, 'JPY')).toBe(1235);
  });

  it('converts a foreign document at its booked rate, and not one without a rate', () => {
    expect(companyRate({ currency: 'KWD' }, 'KWD')).toBe(1);
    expect(companyRate({ currency: '' }, 'KWD')).toBe(1);
    expect(companyRate({ currency: 'usd', exchange_rate: '0.307' }, 'KWD')).toBe(0.307);
    expect(companyRate({ currency: 'USD', exchange_rate: 0 }, 'KWD')).toBeNull();
    expect(companyRate({ currency: 'USD' }, 'KWD')).toBeNull();
    // Without a company currency nothing is converted, as on the server.
    expect(companyRate({ currency: 'USD', exchange_rate: 0.3 }, undefined)).toBe(1);
  });

  it('adds up in the company currency and keeps what cannot be converted apart', () => {
    const mix = sumMoney(
      [
        { total: 100, currency: 'KWD' },
        { total: 1000, currency: 'USD', exchange_rate: 0.307 },
        { total: 50, currency: 'EUR' },
        { total: 25, currency: 'EUR' },
        { total: 10 },
      ],
      total,
      'KWD',
    );
    expect(mix).toEqual({ base: 417, other: [{ currency: 'EUR', amount: 75 }] });
  });

  it('subtracts currency by currency and drops what nets to zero', () => {
    const gross = { base: 500, other: [{ currency: 'EUR', amount: 75 }] };
    const refunds = { base: 20, other: [{ currency: 'EUR', amount: 75 }] };
    expect(addMoney(gross, refunds, -1)).toEqual({ base: 480, other: [] });
  });

  it('writes the company figure, then each other currency', () => {
    const kwd = (value: number) => formatMoney(value, 'KWD');
    const eur = (value: number) => formatMoney(value, 'EUR');
    expect(formatMoneyMix({ base: 417, other: [] }, 'KWD')).toBe(kwd(417));
    expect(formatMoneyMix({ base: 0, other: [] }, 'KWD')).toBe(kwd(0));
    expect(formatMoneyMix({ base: 417, other: [{ currency: 'EUR', amount: 75 }] }, 'KWD')).toBe(
      `${kwd(417)} + ${eur(75)}`,
    );
    expect(formatMoneyMix({ base: 417, other: [{ currency: 'EUR', amount: -5 }] }, 'KWD')).toBe(
      `${kwd(417)} − ${eur(5)}`,
    );
    expect(formatMoneyMix({ base: 0, other: [{ currency: 'EUR', amount: 75 }] }, 'KWD')).toBe(
      eur(75),
    );
  });
});
