import { describe, expect, it } from 'vitest';
import { sortRowsBy } from '@erp/kit/sort';
import { customerWithEmail, knownFigures, portalSortValue, portalSummary } from './portal';

const page = (items: Record<string, unknown>[], total = items.length) => ({
  items: items.map((row, i) => ({ id: String(i), ...row })),
  total,
});

const money = (base: number, other: { currency: string; amount: number }[] = []) => ({
  base,
  other,
});

describe('portalSummary', () => {
  it('adds up till sales and invoices, and counts every sale on record', () => {
    const summary = portalSummary(
      page([{ total: 30 }, { total: 10 }], 120),
      page([{ total: 999 }], 4),
      page([
        { total: 500, balance_due: 80 },
        { total: 20, balance_due: -5 },
      ]),
    );
    expect(summary).toEqual({
      spent: money(560),
      spentSales: 2,
      spentInvoices: 2,
      spentCapped: true,
      purchases: 120,
      average: 140,
      openBalance: money(80),
      balanceCapped: false,
    });
  });

  it('counts one sale and many invoices both, and an invoice raised for a sale once', () => {
    const summary = portalSummary(
      page([{ total: 10, status: 'completed' }]),
      page([]),
      page([
        { total: 4000, status: 'paid' },
        { total: 6000, status: 'sent' },
        { total: 10, status: 'paid', sale_id: 's1' },
      ]),
    );
    expect(summary).toMatchObject({ spent: money(10010), spentSales: 1, spentInvoices: 2 });
  });

  it('falls back to orders for purchases without till sales', () => {
    const summary = portalSummary(
      page([]),
      page([{ total: 1 }], 3),
      page([{ total: 60 }, { total: 40 }], 2),
    );
    expect(summary).toMatchObject({
      spent: money(100),
      spentSales: 0,
      spentInvoices: 2,
      spentCapped: false,
      purchases: 3,
      average: 50,
    });
  });

  it('leaves out sales not paid yet or undone in full, and invoices never billed', () => {
    const summary = portalSummary(
      page([
        { total: 30, status: 'completed' },
        { total: 500, status: 'voided' },
        { total: 70, status: 'refunded' },
        { total: 45, status: 'pending' },
      ]),
      page([]),
      page([
        { total: 100, balance_due: 40, status: 'partially_paid' },
        { total: 900, balance_due: 900, status: 'draft' },
        { total: 300, balance_due: 300, status: 'voided' },
        { total: 200, balance_due: 200, status: 'cancelled' },
      ]),
    );
    expect(summary).toMatchObject({
      spent: money(130),
      spentSales: 1,
      spentInvoices: 1,
      average: 65,
      openBalance: money(40),
    });
  });

  it('puts invoices in the company currency, and ones without a rate per currency', () => {
    const summary = portalSummary(
      page([{ total: 50, status: 'completed' }]),
      page([]),
      page([
        { total: 1000, balance_due: 100, currency: 'USD', exchange_rate: 0.307, status: 'sent' },
        { total: 200, balance_due: 200, currency: 'EUR', status: 'sent' },
        { total: 100, balance_due: 0, currency: 'KWD', status: 'paid' },
      ]),
      'KWD',
    );
    expect(summary).toMatchObject({
      spent: money(457, [{ currency: 'EUR', amount: 200 }]),
      openBalance: money(30.7, [{ currency: 'EUR', amount: 200 }]),
    });
    expect(summary.average).toBeCloseTo(457 / 3);
  });

  it('is all zeros before anything is read', () => {
    expect(portalSummary(undefined, undefined, undefined)).toMatchObject({
      spent: money(0),
      purchases: 0,
      average: 0,
      openBalance: money(0),
      spentCapped: false,
    });
  });
});

describe('knownFigures', () => {
  const ok = { sales: false, orders: false, invoices: false };

  it('trusts every figure when nothing failed', () => {
    expect(knownFigures(page([{ total: 10 }]), ok)).toEqual({
      spent: true,
      purchases: true,
      balance: true,
    });
  });

  it('does not stand in orders for till sales that failed to read', () => {
    expect(knownFigures(undefined, { ...ok, sales: true })).toEqual({
      spent: false,
      purchases: false,
      balance: true,
    });
  });

  it('gives no spend without the invoices, but keeps purchases from till sales', () => {
    const sales = page([{ total: 25 }], 3);
    expect(knownFigures(sales, { sales: false, orders: true, invoices: true })).toEqual({
      spent: false,
      purchases: true,
      balance: false,
    });
  });

  it('marks the fallbacks unknown when there are no till sales and they failed', () => {
    expect(knownFigures(page([]), { sales: false, orders: true, invoices: true })).toEqual({
      spent: false,
      purchases: false,
      balance: false,
    });
  });
});

describe('portalSortValue', () => {
  const rows = [
    { id: 'a', total: '12.5', invoice_date: '2026-11-02' },
    { id: 'b', total: 100, invoice_date: '2026-10-30' },
    { id: 'c', total: null, invoice_date: '' },
    { id: 'd', total: '9', invoice_date: '2026-11-20' },
  ];
  const ids = (sorted: readonly { id: string }[]) => sorted.map((row) => row.id).join('');
  const sorted = (sort: string | undefined) => sortRowsBy(rows, sort, portalSortValue);

  it('keeps the server order without a sort', () => {
    expect(sorted(undefined)).toBe(rows);
  });

  it('orders figures by value and leaves blanks last both ways', () => {
    expect(ids(sorted('total'))).toBe('dabc');
    expect(ids(sorted('-total'))).toBe('badc');
  });

  it('orders days as dates', () => {
    expect(ids(sorted('invoice_date'))).toBe('badc');
    expect(ids(sorted('-invoice_date'))).toBe('dabc');
  });
});

describe('customerWithEmail', () => {
  const rows = [
    { id: 'c1', email: 'joann@shop.com' },
    { id: 'c2', email: ' Ann@Shop.com ' },
    { id: 'c3', email: null },
  ];

  it('picks the customer with that very address, not one that only contains it', () => {
    expect(customerWithEmail(rows, 'ann@shop.com')?.id).toBe('c2');
    expect(customerWithEmail(rows.slice(0, 1), 'ann@shop.com')).toBeNull();
  });

  it('finds nobody for an empty address', () => {
    expect(customerWithEmail([{ id: 'c4', email: '' }], '')).toBeNull();
  });
});
