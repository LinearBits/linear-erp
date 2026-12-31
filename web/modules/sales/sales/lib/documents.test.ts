import { afterEach, describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import {
  DOCUMENT_SPECS,
  documentLines,
  pricesIncludeTax,
  documentSource,
  documentTitle,
  documentTotals,
  dueDayOf,
  invoiceKind,
  paymentState,
  recordPaymentPath,
} from './documents';
import { linkQueries } from './documentLinks';

afterEach(() => setCompanyTimeZone(undefined));

describe('sales documents', () => {
  it('keeps a priced line with a zero subtotal at zero even when the listed price is positive', () => {
    const [line] = documentLines({
      items: [{ name: 'Sample', quantity: 1, unit_price: 12, subtotal: 0, tax_amount: 0 }],
    });
    expect(line?.net).toBe(0);
  });

  it('reads priced lines, percent discounts, and till lines', () => {
    const lines = documentLines({
      items: [
        {
          product_name: 'Desk',
          quantity: 2,
          unit_price: 100,
          subtotal: 190,
          tax_amount: 19,
          discount: 10,
        },
        {
          description: 'Setup',
          quantity: 1,
          unit_price: 50,
          discount: 10,
          discount_type: 'percent',
        },
        {
          item_name: 'Lamp',
          quantity: 1,
          unit_price: 20,
          line_total: 20,
          tax_total: 2,
          sku: 'LMP',
        },
        null,
      ],
    });
    expect(lines).toHaveLength(3);
    expect(lines[0]).toMatchObject({ name: 'Desk', net: 190, tax: 19, discount: 10 });
    expect(lines[1]).toMatchObject({ name: 'Setup', discount: 5, net: 45 });
    expect(lines[2]).toMatchObject({ name: 'Lamp', detail: 'LMP', net: 20, tax: 2 });
  });

  it('treats discount_total and discount_amount as currency amounts even with percent discount_type', () => {
    const lines = documentLines({
      items: [
        {
          product_name: 'A',
          quantity: 2,
          unit_price: 100,
          discount_type: 'percent',
          discount_amount: 15,
        },
        {
          product_name: 'B',
          quantity: 2,
          unit_price: 100,
          discount_type: 'percent',
          discount_total: 25,
        },
      ],
    });
    expect(lines[0]).toMatchObject({ discount: 15, net: 185 });
    expect(lines[1]).toMatchObject({ discount: 25, net: 175 });
  });

  it('lists a discounted till line at the price asked, as its PDF does', () => {
    const item = { name: 'A', quantity: 2, unit_price: 80, line_total: 160, discount_total: 40 };
    const sale = { items: [item], subtotal: 200, discount: 40, tax: 16, total: 176 };
    expect(documentLines(sale)[0]).toMatchObject({ unitPrice: 100, discount: 0, net: 200 });
    expect(documentTotals(DOCUMENT_SPECS.invoice, sale)).toMatchObject({
      subtotal: 200,
      discount: 40,
      total: 176,
    });
    const taxed = { ...item, quantity: 1, unit_price: 50, line_total: 50, discount_total: 45 };
    const inclusive = { items: [{ ...taxed, tax_total: 5 }], subtotal: 100, discount: 45, tax: 5 };
    expect(documentLines({ ...inclusive, total: 55 })[0]).toMatchObject({
      unitPrice: 100,
      discount: 0,
      net: 95,
    });
  });

  it('accepts items stored as a JSON string', () => {
    expect(
      documentLines({ items: '[{"product_name":"A","quantity":1,"unit_price":3}]' }),
    ).toHaveLength(1);
    expect(documentLines({ items: 'not json' })).toHaveLength(0);
  });

  it('prefers stored totals and derives a missing subtotal', () => {
    const spec = DOCUMENT_SPECS.invoice;
    const totals = documentTotals(spec, {
      items: [{ quantity: 2, unit_price: 10 }],
      discount: 2,
      tax: 1.8,
      total: 19.8,
      amount_paid: 5,
    });
    expect(totals).toMatchObject({ subtotal: 20, discount: 2, tax: 1.8, total: 19.8, paid: 5 });
    expect(totals.balance).toBeCloseTo(14.8);
    expect(documentTotals(DOCUMENT_SPECS.quotation, { total: 5 }).paid).toBeNull();
  });

  it('shows the subtotal before the header discount however the server stored it', () => {
    const priced = { subtotal: 810, discount_amount: 50, tax_amount: 0, total: 810 };
    expect(documentTotals(DOCUMENT_SPECS.quotation, priced).subtotal).toBe(860);
    const till = { subtotal: 20, discount: 4, tax: 0, total: 16 };
    expect(documentTotals(DOCUMENT_SPECS.invoice, till).subtotal).toBe(20);
  });

  it('titles drafts without a number', () => {
    expect(documentTitle(DOCUMENT_SPECS.invoice, {})).toBe('Draft invoice');
    expect(documentTitle(DOCUMENT_SPECS.order, { order_number: 'SO-7' })).toBe('Sales order SO-7');
  });

  it('works out payment state and lateness', () => {
    const today = '2026-11-28';
    expect(paymentState({ status: 'paid', total: 100, balance_due: 0 }, today).label).toBe('Paid');
    const late = paymentState(
      {
        status: 'sent',
        total: 100,
        amount_paid: 40,
        balance_due: 60,
        due_at: '2026-11-18T00:00:00Z',
      },
      today,
    );
    expect(late).toMatchObject({ label: 'Overdue', overdueDays: 10, payable: true, balance: 60 });
    expect(late.share).toBeCloseTo(0.4);
    expect(
      paymentState(
        { status: 'partially_paid', total: 100, balance_due: 30, due_at: '2026-12-30' },
        today,
      ),
    ).toMatchObject({ label: 'Partly paid', overdueDays: null });
    expect(paymentState({ status: 'draft', total: 10 }, today).payable).toBe(false);
  });

  it('reads a due instant on the company calendar, an entered date as written', () => {
    setCompanyTimeZone('Africa/Cairo');
    // Issued at 01:00 Cairo time on 28 Nov with 0 days' terms: due that day,
    // which is still 27 Nov in UTC.
    expect(dueDayOf('2026-11-27T23:00:00Z')).toBe('2026-11-28');
    expect(dueDayOf('2026-11-18T00:00:00Z')).toBe('2026-11-18');
    expect(dueDayOf('2026-11-17T18:00:00-06:00')).toBe('2026-11-18');
    expect(dueDayOf('2026-12-30')).toBe('2026-12-30');
    expect(
      paymentState(
        { status: 'sent', total: 10, balance_due: 10, due_at: '2026-11-27T23:00:00Z' },
        '2026-11-28',
      ).label,
    ).toBe('Unpaid');
  });

  it('links Record payment with what finance reads', () => {
    const path = recordPaymentPath({ id: 'inv-1', customer_id: 'c-1' }, 12.345);
    expect(path).toBe(
      '/erp/finance/record-payment?kind=receipt&party=c-1&invoice=inv-1&amount=12.35',
    );
  });

  it('fills Record payment to the invoice currency minor unit', () => {
    const amount = (currency: string, balance: number) =>
      new URLSearchParams(recordPaymentPath({ id: 'inv-1', currency }, balance).split('?')[1]).get(
        'amount',
      );
    expect(amount('KWD', 12.345)).toBe('12.345');
    expect(amount('JPY', 1234.6)).toBe('1235');
    expect(amount('USD', 1.005)).toBe('1.01');
    expect(amount('USD', 0.004)).toBeNull();
    expect(amount('USD', 1e-7)).toBeNull();
  });

  it('finds neighbors on filterable columns', () => {
    expect(linkQueries('quotation', { id: 'q' })).toEqual([
      { id: 'orders', label: 'Sales order', entity: 'SalesOrder', filter: { quotation_id: 'q' } },
    ]);
    const invoice = linkQueries('invoice', { id: 'i', sales_order_id: 'o', sale_id: 's' });
    expect(invoice.map((q) => q.id)).toEqual(['order', 'credit-notes', 'returns']);
    expect(linkQueries('credit-note', { id: 'c', credited_invoice_id: 'i' })[0]).toMatchObject({
      entity: 'Invoice',
      byId: 'i',
    });
    expect(invoiceKind({ invoice_type: 'credit_note' })).toBe('credit-note');
  });

  it('names the system a booked document came from', () => {
    expect(
      documentSource({ external_source: 'linear_learn_stripe', external_ref: 'cs_test_1' }),
    ).toEqual({ label: 'Linear Learn · Stripe', reference: 'cs_test_1' });
    expect(documentSource({ external_source: 'other_system' })).toEqual({
      label: 'other_system',
      reference: '',
    });
    expect(documentSource({ invoice_number: 'INV-1' })).toBeNull();
  });

  it('shows a line in the packs it was entered in', () => {
    const [line] = documentLines({
      id: 'q1',
      items: [
        {
          product_name: 'Cola',
          quantity: 36,
          unit_price: 2.0833,
          unit_of_measure: 'Case',
          units_per_pack: 12,
          pack_quantity: 3,
          pack_price: 25,
        },
      ],
    });
    expect(line).toMatchObject({ quantity: 3, unit: 'Case of 12', unitPrice: 25, net: 75 });
  });
});

it('knows a price that already holds its tax from an amount before tax', () => {
  const says = (item: Record<string, unknown>) =>
    pricesIncludeTax(documentLines({ items: [item] }));
  expect(says({ quantity: 1, unit_price: 5700, subtotal: 5000, tax_amount: 700 })).toBe(true);
  expect(says({ quantity: 2, unit_price: 60, discount: 6, subtotal: 100, tax_amount: 14 })).toBe(
    true,
  );
  expect(says({ quantity: 2, unit_price: 50, subtotal: 100, tax_amount: 14 })).toBe(false);
  expect(says({ quantity: 2, unit_price: 50, subtotal: 100 })).toBe(false);
  expect(
    pricesIncludeTax(
      documentLines({
        items: [{ quantity: 1, unit_price: 1.15, subtotal: 1, tax_amount: 0.15 }],
      }),
      'JPY',
    ),
  ).toBe(false);
  expect(
    pricesIncludeTax(
      documentLines({
        items: [{ quantity: 1, unit_price: 1.005, subtotal: 1, tax_amount: 0.005 }],
      }),
      'KWD',
    ),
  ).toBe(true);
});
