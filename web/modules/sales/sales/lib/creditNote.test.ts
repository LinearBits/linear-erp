import { describe, expect, it } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import {
  checkCreditDraft,
  creditableLines,
  creditableQty,
  creditEstimate,
  creditNoteBlock,
  creditNoteRequest,
  creditOutcome,
  defaultAmount,
  emptyCreditDraft,
  fullCreditDraft,
  issuedCreditText,
  leftNet,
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

const twoKnivesBack: ErpRecord = {
  id: 'cn-old',
  invoice_type: 'credit_note',
  status: 'sent',
  total: 20.06,
  discount: 0,
  items: [{ product_id: 'p1', variant_id: 'v1', quantity: 2, unit_price: 10, discount: 0.66 }],
};
const cancelledNote: ErpRecord = {
  id: 'cn-void',
  status: 'cancelled',
  total: 81.05,
  items: [{ product_id: 'p1', variant_id: 'v1', quantity: 3, unit_price: 10 }],
};

const money = (minor: number) => `EUR ${(minor / 100).toFixed(2)}`;
const draftOf = (...lines: [string, string, boolean?][]): CreditDraftLine[] =>
  lines.map(([quantity, amount, restock]) => ({ quantity, amount, restock: restock ?? false }));

describe('credit note lines', () => {
  it('reads each line at its price less its own discount', () => {
    const [knife, setup] = creditableLines(invoice, [], 2);
    expect(knife).toMatchObject({ name: 'Chef knife', detail: 'KN-1', isProduct: true, net: 2900 });
    expect(setup).toMatchObject({ name: 'Setup', isProduct: false, net: 5000, creditedNet: 0 });
  });

  it('counts issued credit notes against the same product, not cancelled ones', () => {
    const [knife, setup] = creditableLines(invoice, [twoKnivesBack, cancelledNote], 2);
    expect(knife).toMatchObject({ creditedNet: 1934, creditedQty: 2 });
    expect(leftNet(knife!)).toBe(966);
    expect(creditableQty(knife!)).toBe(1);
    expect(setup?.creditedNet).toBe(0);
  });

  it('attributes a returned product to its original line and disallows another restock', () => {
    const item = { product_id: 'p1', quantity: 1, unit_price: 10 };
    const lines = creditableLines(
      { items: [item, { ...item, unit_price: 20 }] },
      [
        {
          status: 'sent',
          items: [
            { ...item, unit_price: 20, discount: 5, restock: true, credited_invoice_line: 1 },
          ],
        },
      ],
      2,
    );

    expect(lines[0]).toMatchObject({ creditedNet: 0, creditedQty: 0, restockedQty: 0 });
    expect(lines[1]).toMatchObject({ creditedNet: 1500, creditedQty: 1, restockedQty: 1 });
    const result = checkCreditDraft(
      lines,
      draftOf(['1', '10', true], ['1', '5', true]),
      'Return',
      2,
      money,
    );
    expect(result.planned).toEqual([{ line: 0, quantity: 1, amount: 1000, restock: true }]);
    expect(result.lineErrors[1]?.quantity).toBe('Only 0 left to put back in stock.');
  });

  it('lets a line only lowered in price be credited in full quantity', () => {
    const reprice: ErpRecord = {
      status: 'sent',
      items: [{ product_id: 'p1', variant_id: 'v1', quantity: 3, unit_price: 1 }],
    };
    const [knife] = creditableLines(invoice, [reprice], 2);
    expect(leftNet(knife!)).toBe(2600);
    expect(creditableQty(knife!)).toBe(3);
  });

  it('gives a quantity its share, and the last of a line all that is left', () => {
    const [knife] = creditableLines(invoice, [], 2);
    expect(defaultAmount(knife!, 1, 2)).toBe(967);
    expect(defaultAmount(knife!, 3, 2)).toBe(2900);
    const [after] = creditableLines(invoice, [twoKnivesBack], 2);
    expect(defaultAmount(after!, 1, 2)).toBe(966);
  });

  it('spreads what a price allowance left over the whole quantity, as the server does', () => {
    const reprice: ErpRecord = {
      status: 'sent',
      items: [{ product_id: 'p1', variant_id: 'v1', quantity: 3, unit_price: 1 }],
    };
    const [knife] = creditableLines(invoice, [reprice], 2);
    // 26.00 left over 3 knives: one is 8.67, not all 26.00 (more than one knife's 10.00).
    expect(defaultAmount(knife!, 1, 2)).toBe(867);
    expect(defaultAmount(knife!, 3, 2)).toBe(2600);
    expect(
      checkCreditDraft(
        [knife!],
        [withQuantity(knife!, { quantity: '3', amount: '', restock: false }, '1', 2)],
        'r',
        2,
        money,
      ).lineErrors,
    ).toEqual({});
  });

  it('credits all that is left of three knives, one lowered by 2.00, in one note', () => {
    const knives: ErpRecord = {
      ...invoice,
      discount: 0,
      items: [{ product_id: 'p1', product_name: 'Knife', quantity: 3, unit_price: 10 }],
    };
    const reduction: ErpRecord = {
      status: 'sent',
      items: [
        {
          product_id: 'p1',
          product_name: 'Knife',
          quantity: 1,
          unit_price: 10,
          discount: 8,
          credited_invoice_line: 0,
        },
      ],
    };
    // 28.00 is left on the 2 knives not yet credited, more than their 20.00.
    const lines = creditableLines(knives, [reduction], 2);
    expect(leftNet(lines[0]!)).toBe(2800);
    expect(defaultAmount(lines[0]!, 2, 2)).toBe(2800);
    const draft = fullCreditDraft(lines, 2);
    expect(draft[0]).toEqual({ quantity: '2', amount: '28.00', restock: false });
    const check = checkCreditDraft(lines, draft, 'r', 2, money);
    expect(check.lineErrors).toEqual({});
    expect(creditNoteRequest('inv-1', 'r', check.planned, 2)['lines']).toEqual([
      { line: 0, quantity: 2, amount: 28 },
    ]);
    // Still no more than is left.
    expect(checkCreditDraft(lines, draftOf(['2', '28.01']), 'r', 2, money).lineErrors).toEqual({
      0: { amount: 'Only EUR 28.00 is left to credit on this line.' },
    });
  });
});

describe('credit note form', () => {
  it('starts with everything left, or nothing', () => {
    const lines = creditableLines(invoice, [twoKnivesBack], 2);
    expect(fullCreditDraft(lines, 2)).toEqual(draftOf(['1', '9.66'], ['1', '50.00']));
    expect(emptyCreditDraft(lines)).toEqual(draftOf(['0', ''], ['0', '']));
  });

  it('follows a new quantity with its amount', () => {
    const [knife] = creditableLines(invoice, [], 2);
    const start = { quantity: '3', amount: '29.00', restock: true };
    expect(withQuantity(knife!, start, '1', 2)).toEqual({
      quantity: '1',
      amount: '9.67',
      restock: true,
    });
    expect(withQuantity(knife!, start, '9', 2).amount).toBe('');
    expect(withQuantity(knife!, start, '0', 2)).toEqual({
      quantity: '0',
      amount: '',
      restock: false,
    });
  });

  it('plans the lines entered and leaves lines at zero out', () => {
    const lines = creditableLines(invoice, [], 2);
    const check = checkCreditDraft(
      lines,
      draftOf(['1', '', true], ['0', '']),
      ' Broken ',
      2,
      money,
    );
    expect(check).toEqual({
      planned: [{ line: 0, quantity: 1, amount: 967, restock: true }],
      lineErrors: {},
      reasonError: null,
      formError: null,
    });
    expect(creditNoteRequest('inv-1', ' Broken ', check.planned, 2)).toEqual({
      invoice_id: 'inv-1',
      reason: 'Broken',
      lines: [{ line: 0, quantity: 1, amount: 9.67, restock: true }],
    });
  });

  it('refuses what the server would refuse, line by line', () => {
    const lines = creditableLines(invoice, [twoKnivesBack], 2);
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
    const lines = creditableLines(invoice, [], 2);
    const check = checkCreditDraft(lines, emptyCreditDraft(lines), '  ', 2, money);
    expect(check.reasonError).toBe('Say why you are crediting this invoice.');
    expect(check.formError).toBe('Enter a quantity on at least one line.');
    expect(checkCreditDraft(lines, [], 'x'.repeat(1001), 2, money).reasonError).toMatch(
      /under 1000/,
    );
  });
});

describe('credit note estimate', () => {
  it('credits the whole invoice exactly', () => {
    const lines = creditableLines(invoice, [], 2);
    const { planned } = checkCreditDraft(lines, fullCreditDraft(lines, 2), 'r', 2, money);
    expect(creditEstimate(invoice, lines, planned, [], 2)).toEqual({
      lines: 7900,
      discount: 790,
      total: 8105,
      creditedBefore: 0,
      leftToCredit: 8105,
    });
  });

  it('shares the invoice discount and tax with part of it', () => {
    const lines = creditableLines(invoice, [], 2);
    const { planned } = checkCreditDraft(lines, draftOf(['1', ''], ['1', '20']), 'r', 2, money);
    // 29.67 of 79.00 carries 2.97 of the discount; 26.70 with tax is 30.44.
    expect(creditEstimate(invoice, lines, planned, [], 2)).toMatchObject({
      lines: 2967,
      discount: 297,
      total: 3044,
    });
  });

  it('takes what is left after earlier notes', () => {
    const lines = creditableLines(invoice, [twoKnivesBack], 2);
    const { planned } = checkCreditDraft(lines, fullCreditDraft(lines, 2), 'r', 2, money);
    expect(creditEstimate(invoice, lines, planned, [twoKnivesBack], 2)).toMatchObject({
      total: 6099,
      creditedBefore: 2006,
      leftToCredit: 6099,
    });
  });

  it('says where the credit goes', () => {
    expect(creditOutcome(invoice, 3044, 2)).toEqual({ offInvoice: 3044, toCustomer: 0 });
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
