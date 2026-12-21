import { describe, expect, it } from 'vitest';
import {
  buildSalePayload,
  currencyDecimals,
  lineTaxRate,
  parseAmount,
  parseSaleTaxRates,
  roundMoney,
  saleTotals,
  taxSettingsOf,
  type SaleTaxRates,
} from './checkout';
import { businessDay, closedOnDay, summarizeDay } from './endOfDay';

const RATES: SaleTaxRates = {
  defaultRate: 14,
  categoryRates: { food: 5 },
  pricesIncludeTax: false,
  currency: 'USD',
};

describe('POS checkout figures', () => {
  it('rounds half away from zero on the decimal form, as the server does', () => {
    expect(roundMoney(1.005, 2)).toBe(1.01);
    expect(roundMoney(2.675, 2)).toBe(2.68);
    expect(roundMoney(-1.005, 2)).toBe(-1.01);
    expect(roundMoney(12.5, 0)).toBe(13);
    expect(currencyDecimals('KWD')).toBe(3);
    expect(currencyDecimals('jpy')).toBe(0);
    expect(currencyDecimals(undefined)).toBe(2);
  });

  it('resolves a line rate: exempt, own rate, category, then the default', () => {
    expect(lineTaxRate(taxSettingsOf({ tax_category: 'Exempt', tax_rate: 10 }), RATES, false)).toBe(
      0,
    );
    expect(lineTaxRate(taxSettingsOf({ tax_rate: 0 }), RATES, false)).toBe(0);
    expect(lineTaxRate(taxSettingsOf({ tax_rate: '7.5' }), RATES, false)).toBe(7.5);
    expect(lineTaxRate(taxSettingsOf({ tax_category: 'FOOD' }), RATES, false)).toBe(5);
    expect(lineTaxRate(taxSettingsOf({ tax_category: 'toys' }), RATES, false)).toBe(14);
    expect(lineTaxRate(null, RATES, false)).toBe(14);
    expect(lineTaxRate(null, RATES, true)).toBe(0);
    expect(taxSettingsOf({ name: 'x' })).toBeNull();
  });

  it('taxes each line on its own and adds tax unless prices include it', () => {
    const lines = [
      { quantity: 3, unitPrice: 0.1, taxRate: 14 },
      { quantity: 1, unitPrice: 9.99, taxRate: 5 },
    ];
    const added = saleTotals(lines, { decimals: 2, pricesIncludeTax: false });
    expect(added.lines).toEqual([
      { gross: 0.3, tax: 0.04 },
      { gross: 9.99, tax: 0.5 },
    ]);
    expect(added).toMatchObject({ subtotal: 10.29, tax: 0.54, total: 10.83 });

    const included = saleTotals([{ quantity: 2, unitPrice: 57, taxRate: 14 }], {
      decimals: 2,
      pricesIncludeTax: true,
    });
    expect(included).toMatchObject({ subtotal: 114, tax: 14, total: 114 });
  });

  it('builds a one-tender sale with change only out of cash', () => {
    const totals = saleTotals([{ quantity: 1, unitPrice: 8.5, taxRate: 0 }], {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const base = {
      session: { id: 's1', register_id: 'r1' },
      customer: null,
      lines: [{ productId: 'p1', name: 'Tea', quantity: 1, unitPrice: 8.5 }],
      totals,
      currency: 'USD',
      decimals: 2,
      idempotencyKey: 'k1',
    };
    const cash = buildSalePayload({ ...base, tender: { method: 'cash', received: 10 } });
    expect(cash).toMatchObject({
      session_id: 's1',
      register_id: 'r1',
      customer_name: 'Walk-in customer',
      total: 8.5,
      payment_method: 'cash',
      amount_received: 10,
      change_given: 1.5,
      idempotency_key: 'k1',
    });
    expect(cash).not.toHaveProperty('customer_id');
    const card = buildSalePayload({ ...base, tender: { method: 'card', reference: ' A12 ' } });
    expect(card).toMatchObject({
      amount_received: 8.5,
      change_given: 0,
      payment_details: { card_references: [{ amount: 8.5, reference: 'A12' }] },
    });
  });

  it('reads amounts and tax rates defensively', () => {
    expect(parseAmount('12,50', 2)).toBe(12.5);
    expect(parseAmount('١٢٫٥٠', 2)).toBe(12.5);
    expect(parseAmount('۲۵۰', 0)).toBe(250);
    expect(parseAmount('1.234', 2)).toBeNull();
    expect(parseAmount('-3', 2)).toBeNull();
    expect(
      parseSaleTaxRates({ default_rate: 14, category_rates: { food: 5 }, currency: 'usd' }),
    ).toEqual({
      defaultRate: 14,
      categoryRates: { food: 5 },
      pricesIncludeTax: false,
      currency: 'USD',
    });
    expect(parseSaleTaxRates({})).toBeNull();
  });
});

describe('POS end of day', () => {
  it('places a close on the company calendar day', () => {
    const late = new Date('2026-11-27T23:30:00Z');
    expect(businessDay(late, 'UTC')).toBe('2026-11-27');
    expect(businessDay(late, 'Africa/Cairo')).toBe('2026-11-28');
    expect(closedOnDay({ closed_at: late.toISOString() }, '2026-11-28', 'Africa/Cairo')).toBe(true);
    expect(closedOnDay({ closed_at: null }, '2026-11-28', 'UTC')).toBe(false);
  });

  it('sums saved closes and keeps uncounted drawers out of the difference', () => {
    const summary = summarizeDay(
      [
        {
          total_sales: 100,
          total_cash: 60,
          total_card: 40,
          expected_balance: 160,
          closing_balance: 158,
          variance: -2,
        },
        {
          total_sales: 50,
          total_cash: 50,
          expected_balance: 150,
          closing_balance: 151,
          variance: 1,
        },
        { total_sales: 20, total_card: 20, closing_balance: null, variance: null },
      ],
      'USD',
    );
    expect(summary).toMatchObject({
      sessions: 3,
      grossSales: 170,
      tenders: { cash: 110, card: 60, mobile: 0, other: 0 },
      expected: 310,
      counted: 309,
      variance: -1,
      short: 1,
      over: 1,
      uncounted: 1,
    });
  });
});
