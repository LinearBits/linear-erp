import { describe, expect, it } from 'vitest';
import { buildImplicitFinalTender, buildNextTenderEntry } from './paymentComposer';

const money = (n: number) => `$${n.toFixed(2)}`;

describe('paymentComposer', () => {
  it('builds loyalty and store-credit tenders with balance checks', () => {
    let i = 0;
    const base = {
      method: 'loyalty' as const,
      amount: '',
      reference: '',
      points: '250',
      decimals: 2,
      suggested: 10,
      left: 10,
      leftForStored: 10,
      creditRemaining: 5,
      storeCreditBalance: 5,
      exchangeRemaining: 0,
      exchangeCredit: null,
      accountRemaining: null,
      accountLeft: null,
      loyalty: { points: 500, rate: 0.01 },
      pointsUsed: 0,
      maxPoints: 500,
      money,
      nextId: () => `t-${++i}`,
    };
    const loyal = buildNextTenderEntry(base);
    expect(loyal).toEqual({
      ok: true,
      entry: { id: 't-1', method: 'loyalty', points: 250, amount: 2.5 },
    });

    const overCredit = buildNextTenderEntry({ ...base, method: 'store_credit', amount: '8' });
    expect(overCredit).toEqual({
      ok: false,
      problem: 'Store credit has only $5.00 available.',
    });

    const missingRef = buildNextTenderEntry({
      ...base,
      method: 'check',
      amount: '4',
      reference: ' ',
    });
    expect(missingRef.ok).toBe(false);
  });

  it('builds implicit final tender for pay-the-rest methods only when due', () => {
    expect(
      buildImplicitFinalTender({
        method: 'cash',
        amount: '',
        reference: '',
        suggested: 12.5,
        left: 12.5,
        decimals: 2,
        accountRemaining: null,
      }),
    ).toEqual({ id: 'last', method: 'cash', amount: 12.5 });

    expect(
      buildImplicitFinalTender({
        method: 'gift_card',
        amount: '10',
        reference: '',
        suggested: 10,
        left: 10,
        decimals: 2,
        accountRemaining: null,
      }),
    ).toBeNull();
  });
});
