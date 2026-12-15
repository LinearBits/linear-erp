import { describe, expect, it } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import {
  checkCreditDraft,
  creditNoteBlock,
  creditNoteRequest,
  creditOutcome,
  emptyCreditDraft,
  fullCreditDraft,
  issuedCreditText,
  leftNet,
  type CreditableLine,
  toMinor,
  withQuantity,
  type CreditDraftLine,
} from './creditNote';

// Three knives at 10 less 1 and a setup at 50, less 7.90 off the invoice,
// with 14% tax: 71.10 + 9.95 = 81.05 (the Go tests' invoice).
const invoice: ErpRecord = {
  id: 'inv-1',
  invoice_type: 'sales',
  status: 'sent',
  invoice_number: 'INV-0042',
  currency: 'EUR',
  discount: 7.9,
  total: 81.05,
  balance_due: 81.05,
  items: [
    {
      product_id: 'p1',
      variant_id: 'v1',
      product_name: 'Chef knife',
      sku: 'KN-1',
      quantity: 3,
      unit_price: 10,
      discount: 1,
    },
    { product_id: '', description: 'Setup', quantity: 1, unit_price: 50 },
  ],
};

const initial: CreditableLine[] = [
  {
    index: 0,
    name: 'Chef knife',
    detail: 'KN-1',
    isProduct: true,
    quantity: 3,
    unitPrice: 10,
    net: 2900,
    creditedNet: 0,
    creditedQty: 0,
    restockedQty: 0,
    creditableQty: 3,
    defaultAmount: 2900,
  },
  {
    index: 1,
    name: 'Setup',
    detail: '',
    isProduct: false,
    quantity: 1,
    unitPrice: 50,
    net: 5000,
    creditedNet: 0,
    creditedQty: 0,
    restockedQty: 0,
    creditableQty: 1,
    defaultAmount: 5000,
  },
];
const partlyCredited: CreditableLine[] = [
  {
    ...initial[0]!,
    creditedQty: 2,
    creditedNet: 1934,
    creditableQty: 1,
    defaultAmount: 966,
  },
  initial[1]!,
];

const money = (minor: number) => `EUR ${(minor / 100).toFixed(2)}`;
const draftOf = (...lines: [string, string, boolean?][]): CreditDraftLine[] =>
  lines.map(([quantity, amount, restock]) => ({
    quantity,
    amount,
    restock: restock ?? false,
  }));

describe('credit note preview lines', () => {
  it('preserves the remaining credit and quantity from the server after a price adjustment', () => {
    const line = {
      ...initial[0]!,
      net: 3000,
      creditedNet: 200,
      creditedQty: 1,
      creditableQty: 2,
      defaultAmount: 2800,
    };
    expect(leftNet(line)).toBe(2800);
    expect(fullCreditDraft([line], 2)).toEqual(draftOf(['2', '28.00']));
    expect(checkCreditDraft([line], draftOf(['2', '28.01']), 'r', 2, money).lineErrors).toEqual({
      0: { amount: 'Only EUR 28.00 is left to credit on this line.' },
    });
  });
  it('refuses a second restock even when a credit balance remains', () => {
    const line = {
      ...initial[0]!,
      restockedQty: 3,
      creditedQty: 3,
      creditedNet: 200,
    };
    expect(checkCreditDraft([line], draftOf(['1', '10', true]), 'r', 2, money).lineErrors).toEqual({
      0: { quantity: 'Only 0 left to put back in stock.' },
    });
  });
});
describe('credit note form', () => {
  it('starts with everything left, or nothing', () => {
    const lines = partlyCredited;
    expect(fullCreditDraft(lines, 2)).toEqual(draftOf(['1', '9.66'], ['1', '50.00']));
    expect(emptyCreditDraft(lines)).toEqual(draftOf(['0', ''], ['0', '']));
  });

  it('requests the server default when the quantity changes', () => {
    const entry = { quantity: '3', amount: '29.00', restock: true };
    expect(withQuantity(entry, '1')).toEqual({
      quantity: '1',
      amount: '',
      restock: true,
      automatic: true,
    });
    expect(withQuantity(entry, '0')).toEqual({
      quantity: '0',
      amount: '',
      restock: false,
      automatic: false,
    });
  });

  it('plans the lines entered and leaves lines at zero out', () => {
    const lines = initial;
    const check = checkCreditDraft(
      lines,
      draftOf(['1', '', true], ['0', '']),
      ' Broken ',
      2,
      money,
    );
    expect(check).toEqual({
      planned: [{ line: 0, quantity: 1, restock: true }],
      lineErrors: {},
      reasonError: null,
      formError: null,
    });
    expect(creditNoteRequest('inv-1', ' Broken ', check.planned, 2)).toEqual({
      invoice_id: 'inv-1',
      reason: 'Broken',
      lines: [{ line: 0, quantity: 1, restock: true }],
    });
  });

  it('refuses what the server would refuse, line by line', () => {
    const lines = partlyCredited;
    const errorsFor = (draft: CreditDraftLine[]) =>
      checkCreditDraft(lines, draft, 'r', 2, money).lineErrors;
    expect(errorsFor(draftOf(['2', ''], ['0', '']))).toEqual({
      0: { quantity: 'Only 1 left to credit.' },
    });
    expect(errorsFor(draftOf(['0', ''], ['2', '']))).toEqual({
      1: { quantity: 'The invoice sold 1.' },
    });
    expect(errorsFor(draftOf(['1', '9.67'], ['0', '']))).toEqual({
      0: { amount: 'Only EUR 9.66 is left to credit on this line.' },
    });
    expect(errorsFor(draftOf(['1', '0'], ['-1', '']))).toEqual({
      0: { amount: 'Enter an amount greater than zero.' },
      1: { quantity: 'Enter a quantity of 0 or more.' },
    });
  });

  it('asks for a reason and at least one line', () => {
    const lines = initial;
    const check = checkCreditDraft(lines, emptyCreditDraft(lines), '  ', 2, money);
    expect(check.reasonError).toBe('Say why you are crediting this invoice.');
    expect(check.formError).toBe('Enter a quantity on at least one line.');
    expect(checkCreditDraft(lines, [], 'x'.repeat(1001), 2, money).reasonError).toMatch(
      /under 1000/,
    );
  });
});

describe('credit note estimate', () => {
  it('says where the credit goes', () => {
    expect(creditOutcome(invoice, 3044, 2)).toEqual({
      offInvoice: 3044,
      toCustomer: 0,
    });
    expect(creditOutcome({ ...invoice, balance_due: 10 }, 3044, 2)).toEqual({
      offInvoice: 1000,
      toCustomer: 2044,
    });
    expect(creditOutcome({ ...invoice, status: 'paid', balance_due: 0 }, 3044, 2)).toEqual({
      offInvoice: 0,
      toCustomer: 3044,
    });
  });
});

describe('credit note rules', () => {
  it('credits only an issued invoice billed here', () => {
    expect(creditNoteBlock(invoice)).toBeNull();
    expect(creditNoteBlock({ ...invoice, status: 'paid' })).toBeNull();
    expect(creditNoteBlock({ ...invoice, status: 'draft' })).toMatch(/issued invoice/);
    expect(creditNoteBlock({ ...invoice, sale_id: 's1' })).toMatch(/return at the till/);
    expect(creditNoteBlock({ ...invoice, external_source: 'linear_learn_stripe' })).toMatch(
      /another system/,
    );
    expect(creditNoteBlock({ ...invoice, invoice_type: 'credit_note' })).toMatch(/sales invoice/);
  });

  it('rounds to the minor unit half away from zero', () => {
    expect(toMinor(1.005, 2)).toBe(101);
    expect(toMinor(0.1 + 0.2, 2)).toBe(30);
    expect(toMinor(12.3455, 3)).toBe(12346);
  });

  it('says where the issued credit went', () => {
    const fmt = (v: number) => `EUR ${v.toFixed(2)}`;
    expect(
      issuedCreditText(
        {
          credit_note_number: 'CN-000001',
          invoice_number: 'INV-0042',
          total: 30.44,
          applied_to_invoice: 20,
          on_account: 10.44,
        },
        fmt,
      ),
    ).toBe(
      "Credit note CN-000001 issued for EUR 30.44: EUR 20.00 off INV-0042, EUR 10.44 on the customer's account.",
    );
    expect(issuedCreditText({ total: 5 }, fmt)).toBe('Credit note issued for EUR 5.00.');
  });
});
