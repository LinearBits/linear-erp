import { describe, expect, it } from 'vitest';
import {
  createPayload,
  currencyChoices,
  discountError,
  draftFromRecord,
  draftSignature,
  emptyDraft,
  isCopyable,
  isEditable,
  lineAmount,
  missingFrom,
  newLine,
  updatePayload,
} from './orderComposer';

const order = {
  id: 'so1',
  status: 'pending',
  customer_id: 'c1',
  discount_amount: 5,
  notes: 'Ring first',
  delivery_date: '2026-12-30T00:00:00Z',
  payment_terms: 'net_15',
  items: [
    {
      product_id: 'desk',
      product_name: 'Desk',
      quantity: 2,
      unit_price: 100,
      discount: 10,
      discount_type: 'percent',
      subtotal: 180,
      tax_amount: 25.2,
      unit_of_measure: 'pcs',
    },
  ],
};

describe('order composer drafts', () => {
  it('starts a line at one unit, free, with its own id', () => {
    const first = newLine();
    const second = newLine();
    expect(first).toMatchObject({
      productId: '',
      variantId: '',
      description: '',
      quantity: 1,
      unitPrice: 0,
      discount: 0,
    });
    expect(first.id).not.toBe(second.id);
  });

  it('prices a line after its discount, reading a blank as zero', () => {
    const line = { ...newLine(), quantity: 3, unitPrice: 2.5 };
    expect(lineAmount(line)).toBe(7.5);
    expect(lineAmount({ ...line, discount: 10 })).toBe(6.75);
    expect(lineAmount({ ...line, discount: 1, discountPercent: false })).toBe(6.5);
    expect(lineAmount({ ...line, discount: 9, discountPercent: false })).toBe(0);
    expect(lineAmount({ ...newLine(), quantity: Number.NaN, unitPrice: 4 })).toBe(0);
    expect(discountError([line, { ...line, discount: 9, discountPercent: false }])).toBe(
      'The discount on line 2 is more than the line.',
    );
    expect(discountError([{ ...line, discount: 100 }])).toBeNull();
  });

  it('reads a fresh form the same as a saved one and an edit as different', () => {
    const base = emptyDraft('USD');
    const pristine = draftSignature(base);
    const withLine = (patch: object) => ({ ...base, lines: [{ ...newLine(), ...patch }] });
    expect(draftSignature({ ...base, discount: '', notes: '  ', lines: [newLine()] })).toBe(
      pristine,
    );
    expect(draftSignature(withLine({ description: ' Desk ' }))).toBe(
      draftSignature(withLine({ description: 'Desk' })),
    );
    expect(draftSignature({ ...base, fields: { terms: ' ' } })).toBe(pristine);
    for (const changed of [
      { ...base, customerId: 'c1' },
      { ...base, discount: '5' },
      { ...base, currency: 'EUR' },
      { ...base, fields: { terms: 'Cash' } },
      withLine({ quantity: 2 }),
      withLine({ discount: 2 }),
    ])
      expect(draftSignature(changed)).not.toBe(pristine);
  });

  it('says what a draft still misses', () => {
    const base = emptyDraft('USD');
    expect(missingFrom('SalesOrder', base)).toBe('Pick a customer');
    const named = { ...base, customerId: 'c1' };
    expect(missingFrom('SalesOrder', named)).toBe('Pick a product on every line');
    expect(missingFrom('Invoice', named)).toBe('Give every line a product or a description');
    const line = { ...newLine(), description: 'Fitting' };
    expect(missingFrom('Invoice', { ...named, lines: [line] })).toBeNull();
    expect(missingFrom('Invoice', { ...named, lines: [{ ...line, quantity: 0 }] })).toBe(
      'Give every line a quantity above zero',
    );
  });

  it('sends only what changed on a saved order, and clears what was emptied', () => {
    const before = draftFromRecord('SalesOrder', order, false, 'USD');
    expect(before.fields).toMatchObject({ delivery_date: '2026-12-30', payment_terms: 'net_15' });
    expect(updatePayload('SalesOrder', before, before)).toEqual({});
    const line = before.lines[0]!;
    expect(
      updatePayload('SalesOrder', before, {
        ...before,
        fields: { ...before.fields, delivery_date: '', warehouse_id: 'w1' },
        lines: [{ ...line, quantity: 3 }],
      }),
    ).toEqual({
      delivery_date: null,
      warehouse_id: 'w1',
      items: [
        {
          product_id: 'desk',
          product_name: 'Desk',
          product_variant_id: undefined,
          quantity: 3,
          unit_price: 100,
          discount: 10,
          discount_type: 'percent',
          unit_of_measure: 'pcs',
        },
      ],
    });
  });

  it('starts a copy without the dates, reference and units of the original', () => {
    const invoice = {
      id: 'i1',
      status: 'sent',
      invoice_type: 'sales',
      customer_id: 'c1',
      sales_order_id: 'so1',
      invoice_date: '2026-12-01T00:00:00Z',
      due_at: '2026-12-31T00:00:00Z',
      reference: 'PO-9',
      payment_terms: 'net_30',
      currency: 'EUR',
      items: [
        {
          product_id: 'saw',
          variant_id: 'v1',
          product_name: 'Saw',
          quantity: 1,
          unit_price: 40,
          serial_numbers: ['S1'],
          sales_order_line: 0,
          warehouse_id: 'w1',
        },
      ],
    };
    const copy = createPayload('Invoice', draftFromRecord('Invoice', invoice, true, 'USD'));
    expect(copy).toEqual({
      customer_id: 'c1',
      currency: 'EUR',
      discount: 0,
      payment_terms: 'net_30',
      items: [
        {
          product_id: 'saw',
          variant_id: 'v1',
          description: 'Saw',
          quantity: 1,
          unit_price: 40,
          warehouse_id: 'w1',
        },
      ],
    });
  });

  it('knows which documents can change and which can be copied', () => {
    expect(isEditable('SalesOrder', order)).toBe(true);
    expect(isEditable('SalesOrder', { ...order, status: 'confirmed' })).toBe(false);
    const invoice = { id: 'i', status: 'draft', invoice_type: 'sales', items: order.items };
    expect(isEditable('Invoice', invoice)).toBe(true);
    expect(isEditable('Invoice', { ...invoice, invoice_type: 'credit_note' })).toBe(false);
    expect(isCopyable('Invoice', { ...invoice, status: 'paid' })).toBe(true);
    expect(isCopyable('Invoice', { ...invoice, sale_id: 's1' })).toBe(false);
  });

  it('offers the company currency first, then the ones Settings allows', () => {
    expect(currencyChoices(null, 'EGP', 'EGP')).toEqual(['EGP']);
    expect(currencyChoices({ settings: { document_currencies: ['USD'] } }, 'EGP', 'KWD')).toEqual([
      'EGP',
      'KWD',
      'USD',
    ]);
    expect(currencyChoices({ settings: '{}' }, 'EGP', 'EGP')).toContain('SAR');
  });
});
