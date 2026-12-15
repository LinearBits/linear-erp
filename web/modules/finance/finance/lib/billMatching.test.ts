import { describe, expect, it, vi } from 'vitest';

const call = vi.hoisted(() => vi.fn<(name: string, payload: unknown) => Promise<unknown>>());
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (name: string, payload: unknown) => call(name, payload),
}));
vi.mock('@erp/erpPaths', () => ({
  erpModulePath: (module: string, sub: string) => `/erp/${module}/${sub}`,
}));

import {
  billPath,
  daysLabel,
  earlierBillsNote,
  fetchBillMatching,
  isCompared,
  isException,
  issueLabel,
  nextStep,
  verdictCopy,
  type BillMatch,
} from './billMatching';

const match = (patch: Partial<BillMatch>): BillMatch => ({
  bill_id: 'b-1',
  number: '',
  supplier_id: 'v-1',
  supplier_name: 'Nile Paper Co.',
  supplier_ref: 'INV-2041',
  status: 'draft',
  currency: 'USD',
  date: '2026-11-20',
  total: 1336,
  receipt_id: 'r-1',
  receipt_number: 'GRN-0001',
  purchase_order_id: 'po-1',
  purchase_order_number: 'PO-0001',
  days_waiting: 5,
  earlier_bills: 0,
  verdict: 'price_and_quantity',
  lines: [],
  billed: 1336,
  expected: 1100,
  variance: 236,
  ...patch,
});

const money = (value: number) => `USD ${value.toFixed(2)}`;

describe('fetchBillMatching', () => {
  it('asks with the tolerance in the shape the function decodes', async () => {
    call.mockResolvedValue({ bills: [] });
    await fetchBillMatching({ price_percent: 2, quantity_percent: 0 });
    expect(call).toHaveBeenCalledWith('getBillMatching', {
      tolerance: { price_percent: 2, quantity_percent: 0 },
    });
  });
});

describe('verdicts and issues', () => {
  it('names every verdict and tells an exception from the rest', () => {
    expect(verdictCopy('matched')).toEqual({ label: 'Matches', tone: 'good' });
    expect(verdictCopy('price_and_quantity').tone).toBe('bad');
    expect(verdictCopy('no_receipt')).toEqual({ label: 'No goods receipt', tone: 'warn' });
    expect(verdictCopy('something_new')).toEqual({ label: 'something new', tone: 'muted' });
    expect(isException(match({ verdict: 'price' }))).toBe(true);
    expect(isException(match({ verdict: 'currency' }))).toBe(true);
    expect(isException(match({ verdict: 'matched' }))).toBe(false);
    expect(isException(match({ verdict: 'no_receipt' }))).toBe(false);
  });

  it('names line issues', () => {
    expect(issueLabel('over_billed')).toBe('Billed more than received');
    expect(issueLabel('not_received')).toBe('Not on the receipt');
    expect(issueLabel('later_issue')).toBe('later issue');
  });
});

describe('nextStep', () => {
  const line = (issues: string[], exception: boolean) => ({
    description: 'Paper',
    ordered: 12,
    received: 10,
    billed: 12,
    ordered_price: 100,
    billed_price: 103,
    variance: 236,
    issues,
    exception,
  });

  it('says what the difference is and what to do', () => {
    expect(nextStep(match({}), money)).toContain(
      'In all it charges USD 236.00 more than what was received',
    );
    expect(nextStep(match({ verdict: 'price', variance: -40 }), money)).toContain(
      'In all it charges USD 40.00 less',
    );
    expect(nextStep(match({ verdict: 'matched', variance: 0 }), money)).toBe(
      'It says what was received at the ordered prices. Check it against the supplier’s invoice and issue it.',
    );
    expect(
      nextStep(match({ verdict: 'matched', status: 'sent', variance: 0 }), money),
    ).not.toContain('issue it');
    expect(nextStep(match({ verdict: 'no_receipt' }), money)).toContain(
      'No goods receipt is linked',
    );
    expect(nextStep(match({ verdict: 'currency' }), money)).toContain('another currency');
  });

  it('does not call a bill exact when it only falls inside what is allowed', () => {
    // Billed short is not held against the bill, but it is not "as received".
    const short = nextStep(match({ verdict: 'matched', variance: -200 }), money);
    expect(short).toContain('USD 200.00 less');
    expect(short).not.toContain('It says what was received');
    expect(nextStep(match({ verdict: 'matched', variance: 12 }), money)).toContain(
      'USD 12.00 more than what was received at the ordered prices, inside the tolerance',
    );
  });

  it('leads with what is wrong on the lines when the differences net out', () => {
    const lines = [
      line(['over_billed', 'price_above'], true),
      line(['under_billed'], false),
      line(['price_above'], true),
    ];
    const netted = nextStep(match({ verdict: 'price_and_quantity', variance: 0, lines }), money);
    expect(netted).toMatch(/^Lines are billed more than received, above the ordered price\. /);
    expect(netted).toContain('In all it comes to what was received at the ordered prices.');
    const under = nextStep(match({ verdict: 'price', variance: -30, lines }), money);
    expect(under).toMatch(/^Lines are billed more than received, above the ordered price\. /);
    expect(under).toContain('Agree the difference with the supplier');
  });

  it('says when other bills on the receipt were counted first', () => {
    expect(earlierBillsNote({ earlier_bills: 0 })).toBe('');
    expect(earlierBillsNote({ earlier_bills: 1 })).toMatch(
      /^Another bill on this receipt comes before/,
    );
    expect(earlierBillsNote({ earlier_bills: 3 })).toMatch(
      /^3 other bills on this receipt come before/,
    );
  });

  it('knows which bills were held against a receipt at all', () => {
    expect(isCompared({ verdict: 'matched' })).toBe(true);
    expect(isCompared({ verdict: 'price' })).toBe(true);
    expect(isCompared({ verdict: 'no_receipt' })).toBe(false);
    expect(isCompared({ verdict: 'currency' })).toBe(false);
  });
});

describe('links and labels', () => {
  it('opens the bill on its screen', () => {
    expect(billPath('b-9')).toBe('/erp/finance/bills?record=b-9');
    expect(daysLabel(1)).toBe('1 day');
    expect(daysLabel(12)).toBe('12 days');
  });
});
