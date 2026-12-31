import { describe, expect, it } from 'vitest';
import {
  methodLabel,
  refundGroups,
  priorityOption,
  returnLinks,
  rmaEligibilitySummary,
  rmaMove,
  summarizeRefunds,
  widerWindow,
  windowRefunds,
} from './returnsHub';

describe('returns hub', () => {
  it('moves RMA requests only by their lifecycle steps', () => {
    expect(rmaMove({ status: 'draft' }, 'submitted')?.id).toBe('submit');
    expect(rmaMove({ status: 'submitted' }, 'approved')?.id).toBe('approve');
    expect(rmaMove({ status: 'submitted' }, 'rejected')?.id).toBe('reject');
    expect(rmaMove({ status: 'draft' }, 'approved')).toBeNull();
    expect(rmaMove({ status: 'approved' }, 'rejected')).toBeNull();
  });

  it('summarizes persisted eligibility_policy outcomes for RMA cards', () => {
    expect(
      rmaEligibilitySummary({
        id: 'r1',
        raw_payload: {
          eligibility_policy: {
            restocking_fee_pct: 10,
            resolution: 'refund',
            reason: 'opened_restocking',
          },
        },
      }),
    ).toEqual({ label: '10% restocking · Refund', reason: 'Opened restocking' });

    expect(
      rmaEligibilitySummary({
        id: 'r2',
        raw_payload: JSON.stringify({
          eligibility_policy: {
            restocking_fee_pct: 0,
            resolution: 'replace',
            auto_approve: true,
          },
        }),
      }),
    ).toEqual({ label: 'No restocking fee · Replace · Auto-approved', reason: undefined });

    expect(rmaEligibilitySummary({ id: 'r3' })).toBeNull();
  });

  it('sums standing refunds by payback method', () => {
    const summary = summarizeRefunds([
      { total: 30, payment_method_refunded: 'cash', restocking_fee: 2 },
      { total: 50, payment_method_refunded: 'Card' },
      { total: 20, payment_method_refunded: 'cash' },
      { total: 99, voided: true },
    ]);
    expect(summary).toMatchObject({ count: 3, refunded: 100, restockingFees: 2, voided: 1 });
    expect(summary.byMethod).toEqual([
      { method: 'cash', amount: 50, count: 2 },
      { method: 'card', amount: 50, count: 1 },
    ]);
  });

  it('links a return to its sale, invoice, and customer', () => {
    const links = returnLinks({
      sale_id: 's1',
      invoice_number: 'INV-9',
      customer_id: 'c1',
      customer_name: 'Ana',
    });
    expect(links.map((l) => l.key)).toEqual(['sale', 'invoice', 'customer']);
    expect(links[1]?.to).toBe('/erp/sales/invoices?f.sale_id=s1&status=all');
    expect(links[1]?.label).toBe('Invoice INV-9');
    expect(returnLinks({})).toEqual([]);
  });

  it('reads priorities and payback methods as words', () => {
    expect(priorityOption('URGENT')).toMatchObject({ label: 'Urgent', tone: 'bad' });
    expect(priorityOption('later')).toEqual({ value: 'later', label: 'later', tone: 'neutral' });
    expect(priorityOption(null).label).toBe('—');
    expect(methodLabel('store_credit')).toBe('Store credit');
    expect(methodLabel('cash')).toBe('Cash');
  });

  it('widens the look-back window one step at a time', () => {
    const windows = ['30', '90', '365'] as const;
    expect(widerWindow('30', windows)).toBe('90');
    expect(widerWindow('90', windows)).toBe('365');
    expect(widerWindow('365', windows)).toBeNull();
    expect(widerWindow('7' as '30', windows)).toBeNull();
  });
});

describe('windowRefunds', () => {
  it('keeps currencies separate even when an older server only returns combined totals', () => {
    const groups = refundGroups(
      [
        { id: 'e', total: 5, raw_payload: '{"currency":"EUR"}' },
        { id: 'u', total: 10, raw_payload: { currency: 'USD' } },
      ],
      { count: 400, refunded: 999, voided: 51 },
      'USD',
      { USD: 200, EUR: 100 },
    );
    expect(groups.voided).toBe(51);
    expect(groups.groups.map((group) => [group.currency, group.summary.refunded])).toEqual([
      ['EUR', 5],
      ['USD', 10],
    ]);
    expect(groups.groups.every((group) => group.summary.sampled)).toBe(true);
  });

  it('keeps unknown-currency rows in a separate group when sale currency lookup fails', () => {
    const groups = refundGroups(
      [
        { id: 'u', total: 10, raw_payload: { currency: 'USD' } },
        { id: 'x', total: 5, sale_id: 's-missing' },
      ],
      { count: 2, refunded: 15, voided: 0 },
      'USD',
      undefined,
      true,
    );
    expect(groups.groups.map((g) => g.currency)).toEqual(['USD', '']);
  });
  const sample = summarizeRefunds([
    { id: 'r1', total: 10, restocking_fee: 1, payment_method_refunded: 'cash' },
    { id: 'r2', total: 5, voided: true },
  ]);

  it('uses the rows read, marked sampled, until the server totals arrive', () => {
    const figures = windowRefunds(sample, undefined);
    expect(figures).toMatchObject({ count: 1, refunded: 10, restockingFees: 1, voided: 1 });
    expect(figures.sampled).toBe(true);
  });

  it('takes every return in the window from the server totals, largest method first', () => {
    const figures = windowRefunds(sample, {
      count: 250,
      refunded: 9000,
      restocking_fees: 40,
      by_method: [
        { method: 'card', amount: 3000, count: 90 },
        { method: 'Cash', amount: 6000, count: 160 },
      ],
    });
    expect(figures).toMatchObject({ count: 250, refunded: 9000, restockingFees: 40, voided: 1 });
    expect(figures.sampled).toBe(false);
    expect(figures.byMethod.map((row) => row.method)).toEqual(['cash', 'card']);
  });
});
