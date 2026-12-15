import { describe, expect, it } from 'vitest';
import {
  amountMinor,
  buildRefundPayload,
  creditOn,
  hasRefundableCredit,
  refundableCurrencies,
  refundPlan,
  type RefundableCurrency,
} from './refundCredit';

const USD: RefundableCurrency = {
  currency: 'USD',
  available: 150,
  sources: [
    { kind: 'credit_note', id: 'cn-1', available: 100 },
    { kind: 'payment', id: 'pay-1', available: 50 },
  ],
};
const form = { amount: '150', accountId: 'acc-1', date: '2026-03-01', reference: '', notes: '' };

describe('refundable credit', () => {
  it('keeps the currencies with credit left', () => {
    const credit = {
      currencies: [USD, { currency: 'EUR', available: 0 }, { currency: 'KWD', available: 1.5 }],
    };
    expect(refundableCurrencies(credit).map((c) => c.currency)).toEqual(['USD', 'KWD']);
    expect(hasRefundableCredit(credit)).toBe(true);
    expect(hasRefundableCredit({ currencies: [] })).toBe(false);
    expect(hasRefundableCredit(null)).toBe(false);
    // Anything else the resource holds (another endpoint's answer) is no credit.
    expect(hasRefundableCredit({ balance: -20 } as never)).toBe(false);
  });

  it('reads amounts in the currency’s minor units', () => {
    expect(amountMinor('12.5', 2)).toBe(1250);
    expect(amountMinor('1,250.00', 2)).toBe(125000);
    expect(amountMinor('1.2345', 3)).toBeNull();
    expect(amountMinor('-3', 2)).toBeNull();
    expect(amountMinor('7', 0)).toBe(7);
  });
});

describe('buildRefundPayload', () => {
  it('builds the refund in the credit’s currency', () => {
    const built = buildRefundPayload(
      'receivable',
      'cust-1',
      USD,
      { ...form, amount: '120.5', reference: ' TRF-1 ' },
      '2026-03-02',
      2,
    );
    expect(built).toEqual({
      payload: {
        side: 'receivable',
        party_id: 'cust-1',
        amount: 120.5,
        currency: 'USD',
        payment_account_id: 'acc-1',
        date: '2026-03-01',
        reference: 'TRF-1',
      },
    });
  });

  it('points at the first field to fix', () => {
    const at = (patch: Partial<typeof form>, side: 'receivable' | 'payable' = 'receivable') =>
      buildRefundPayload(side, 'p', USD, { ...form, ...patch }, '2026-03-02', 2);
    expect(at({ amount: '0' })).toMatchObject({ field: 'amount' });
    expect(at({ amount: '1.234' })).toMatchObject({
      field: 'amount',
      error: 'Enter an amount above zero with at most 2 decimal places.',
    });
    expect(at({ amount: '150.01' })).toMatchObject({
      field: 'amount',
      error: 'The amount is more than the customer’s credit. Lower it.',
    });
    expect(at({ amount: '151' }, 'payable')).toMatchObject({
      error: 'The amount is more than the supplier owes back. Lower it.',
    });
    expect(at({ accountId: ' ' }, 'payable')).toMatchObject({
      field: 'accountId',
      error: 'Choose the cash or bank account the money came into.',
    });
    expect(at({ date: '' })).toMatchObject({ field: 'date' });
    expect(at({ date: '2026-03-03' })).toMatchObject({
      field: 'date',
      error: 'The refund date is after today. Use today or an earlier day.',
    });
  });
});

describe('refundPlan', () => {
  it('uses the credits oldest first, the last one in part', () => {
    expect(refundPlan(USD.sources, 120, 2).map((p) => [p.source.id, p.take])).toEqual([
      ['cn-1', 100],
      ['pay-1', 20],
    ]);
    expect(refundPlan(USD.sources, 0, 2)).toEqual([]);
    expect(refundPlan(USD.sources, 0.1 + 0.2, 2).map((p) => p.take)).toEqual([0.3]);
  });
});

describe('a refund dated before its credit', () => {
  const dated: RefundableCurrency = {
    currency: 'USD',
    available: 150,
    sources: [
      { kind: 'credit_note', id: 'cn-1', date: '2026-01-05', available: 100 },
      { kind: 'payment', id: 'pay-1', date: '2026-02-01', available: 50 },
    ],
  };
  const at = (date: string, amount = '150') =>
    buildRefundPayload('receivable', 'cust-1', dated, { ...form, amount, date }, '2026-03-02', 2);

  it('counts only the credit that existed on the refund day', () => {
    expect(creditOn(dated, '2026-01-15')).toMatchObject({ available: 100 });
    expect(creditOn(dated, '2026-01-15').sources?.map((s) => s.id)).toEqual(['cn-1']);
    expect(creditOn(dated, '2026-02-01').available).toBe(150);
  });

  it('asks for a later date, or a lower amount, instead of posting before the credit', () => {
    expect(at('2026-01-01')).toMatchObject({
      field: 'date',
      error: 'The credit dates from 2026-01-05. Date the refund on or after it.',
    });
    expect(at('2026-01-15')).toMatchObject({
      field: 'date',
      error:
        'Part of this credit dates from after the refund date. Date the refund later or lower the amount.',
    });
    expect(at('2026-01-15', '100')).toHaveProperty('payload');
    expect(at('2026-02-01')).toHaveProperty('payload');
  });
});
