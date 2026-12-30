import { describe, expect, it } from 'vitest';
import {
  billingTotals,
  fromMinor,
  invoiceTone,
  safeExternalUrl,
  subscriptionTone,
} from './billing';
import { accountLedgerPath, openItemPath, recordPaymentPath } from './links';

describe('workspace billing', () => {
  it('converts provider minor units by currency', () => {
    expect(fromMinor(1999, 'usd')).toBe(19.99);
    expect(fromMinor(500, 'JPY')).toBe(500);
    expect(fromMinor(1500, 'kwd')).toBe(1.5);
    expect(fromMinor(undefined, 'usd')).toBe(0);
  });

  it('totals paid and open invoices per currency', () => {
    const totals = billingTotals([
      { id: '1', status: 'paid', currency: 'usd', amount_paid: 2000, amount_remaining: 0 },
      { id: '2', status: 'paid', currency: 'usd', amount_paid: 1000, amount_remaining: 0 },
      { id: '3', status: 'open', currency: 'usd', amount_paid: 0, amount_remaining: 2500 },
      { id: '4', status: 'void', currency: 'eur', amount_paid: 0, amount_remaining: 900 },
    ]);
    expect(totals.paid.get('USD')).toBe(30);
    expect(totals.due.get('USD')).toBe(25);
    expect(totals.due.has('EUR')).toBe(false);
    expect(totals.paidCount).toBe(2);
    expect(totals.openCount).toBe(1);
  });

  it('uses the unpaid balance when the provider omits the remaining amount', () => {
    const totals = billingTotals([
      { id: '1', status: 'open', currency: 'kwd', amount_due: 1001, amount_paid: 1 },
    ]);
    expect(totals.due.get('KWD')).toBe(1);
    expect(totals.incomplete).toBe(false);
    expect(billingTotals([{ id: '2', status: 'open', currency: 'usd' }]).incomplete).toBe(true);
  });

  it('tones statuses and keeps only https links', () => {
    expect(invoiceTone('paid')).toBe('good');
    expect(invoiceTone('open')).toBe('warn');
    expect(invoiceTone('void')).toBe('bad');
    expect(subscriptionTone('past_due')).toBe('warn');
    expect(subscriptionTone('trialing')).toBe('accent');
    expect(safeExternalUrl('https://invoice.example.com/i/1')).toBe(
      'https://invoice.example.com/i/1',
    );
    expect(safeExternalUrl('javascript:alert(1)')).toBeNull();
    expect(safeExternalUrl('http://plain.example.com')).toBeNull();
    expect(safeExternalUrl(undefined)).toBeNull();
  });
});

describe('finance drill-down links', () => {
  it('opens the document behind an open item', () => {
    expect(openItemPath({ kind: 'invoice', type: 'sales', id: 'i1' })).toBe(
      '/erp/sales/invoices?record=i1',
    );
    expect(openItemPath({ kind: 'invoice', type: 'credit_note', id: 'c1' })).toBe(
      '/erp/sales/credit-notes?record=c1',
    );
    expect(openItemPath({ kind: 'invoice', type: 'purchase', id: 'b1' })).toBe(
      '/erp/finance/bills?record=b1',
    );
    expect(openItemPath({ kind: 'payment', type: 'receipt', id: 'p1' })).toBe(
      '/erp/finance/payments?record=p1',
    );
  });

  it('fills in the record-payment form', () => {
    expect(recordPaymentPath('receivable', { id: 'i1', party_id: 'c1', amount: 120.5 })).toBe(
      '/erp/finance/record-payment?kind=receipt&party=c1&invoice=i1&amount=120.5',
    );
    expect(
      recordPaymentPath('payable', { id: 'b1', party_id: 's1', amount: 50, foreign_amount: 1.5 }),
    ).toBe('/erp/finance/record-payment?kind=disbursement&party=s1&invoice=b1');
    expect(recordPaymentPath('payable')).toBe('/erp/finance/record-payment?kind=disbursement');
    expect(accountLedgerPath('a1', '2026-11-01', '2026-11-28')).toBe(
      '/erp/finance/account-ledger?account=a1&from=2026-11-01&to=2026-11-28',
    );
  });
});
