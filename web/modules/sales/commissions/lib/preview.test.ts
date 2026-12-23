import { describe, expect, it } from 'vitest';
import { previewBasis } from './preview';

const money = (value: number) => `$${value.toFixed(2)}`;

describe('previewBasis', () => {
  it('names the percentage rule and its rate', () => {
    expect(
      previewBasis(
        { commission_amount: 50, rule_name: 'Floor staff', commission_type: 'percentage', rate: 5 },
        money,
      ),
    ).toBe('Floor staff · 5% rate');
  });

  it('shows a fixed-amount rule as an amount per sale, not a percent', () => {
    expect(
      previewBasis({ rule_name: 'Flat bonus', commission_type: 'fixed_amount', rate: 12.5 }, money),
    ).toBe('Flat bonus · $12.50 per sale');
  });

  it('shows the logic tier of a tiered rule', () => {
    expect(
      previewBasis({ rule_name: 'Tiers', commission_type: 'tiered', tier: 'gold' }, money),
    ).toBe('Tiers · Tier gold');
  });

  it('says when an invoice earns, and when no rule counts invoices', () => {
    const flat = {
      rule_name: 'Reps',
      commission_type: 'fixed_amount',
      rate: 20,
      earn_on: 'issued',
    };
    expect(previewBasis(flat, money, 'invoice')).toBe(
      'Reps · $20.00 per invoice · earned when it is issued',
    );
    expect(previewBasis({ commission_amount: 0 }, money, 'invoice')).toBe(
      'No active rule counts invoices for this person',
    );
  });

  it('falls back when no rule decided the amount', () => {
    expect(previewBasis({ commission_amount: 0 }, money)).toBe('Active commission rules applied');
  });
});
