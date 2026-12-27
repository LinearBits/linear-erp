import { describe, expect, it } from 'vitest';
import { composerFields } from './composerFields';
import { emptyDraft, newLine, type DocKind, type DocumentDraft } from './orderComposer';
import { ORDER_TEMPLATES } from './orderTemplateList';
import {
  describeOrderTemplate,
  kindsFor,
  layOrderTemplate,
  orderTemplateValues,
  takeKeptValues,
  templateKinds,
  type LaidOrderTemplate,
} from './orderTemplates';

const TODAY = '2026-06-15';
const start = emptyDraft('USD');
const template = (id: string) => {
  const found = ORDER_TEMPLATES.find((item) => item.id === id);
  if (!found) throw new Error(`no template ${id}`);
  return found;
};
const lay = (
  id: string,
  kind: DocKind,
  draft: DocumentDraft = start,
  laid: LaidOrderTemplate | null = null,
) =>
  layOrderTemplate({
    id,
    values: template(id).payload,
    kind,
    draft,
    start,
    laid,
    allowed: () => true,
    today: TODAY,
  });
const context = { refLabels: new Map([['c1', 'Northwind']]), fallbackCurrency: 'USD' };

describe('documents to start from', () => {
  it('name fields and choices their document has, and sell only in words on an invoice', () => {
    const problems: string[] = [];
    for (const { id, payload } of ORDER_TEMPLATES) {
      const kinds = templateKinds(payload);
      if (kinds.length === 0) problems.push(`${id} starts nothing`);
      for (const kind of kinds) {
        const known = new Map(composerFields(kind).map((field) => [field.key, field]));
        for (const [key, value] of Object.entries(payload)) {
          if (key === 'kinds' || key === 'notes') continue;
          if (key === 'lines') {
            if (kind !== 'Invoice') problems.push(`${id}: ${kind} lines need a product`);
            continue;
          }
          const field = known.get(key);
          if (!field) problems.push(`${id}: ${key} is not on ${kind}`);
          else if (field.options && !field.options.some((option) => option.value === value))
            problems.push(`${id}: ${key} cannot be ${String(value)}`);
        }
        const { draft } = lay(id, kind);
        if (/@|\{\{/.test(JSON.stringify(draft))) problems.push(`${id}: a day is not worked out`);
      }
    }
    expect(problems).toEqual([]);
    expect(new Set(ORDER_TEMPLATES.map((item) => item.title)).size).toBe(ORDER_TEMPLATES.length);
  });
});

describe('laying a template over a document', () => {
  it('fills the form and writes the month on the line', () => {
    const { draft } = lay('retainer-invoice', 'Invoice');
    expect(draft.fields['payment_terms']).toBe('net_15');
    expect(draft.lines).toMatchObject([
      { description: 'Retainer for June 2026', quantity: 1, unitPrice: 0, manualPrice: false },
    ]);
    expect(lay('product-quote', 'Quotation').draft.fields['valid_until']).toBe('2026-06-29');
  });

  it('keeps what was typed, says so, and gives the template’s on request', () => {
    const typed = {
      ...start,
      customerId: 'c1',
      notes: 'Call first',
      lines: [{ ...newLine(), description: 'Site visit' }],
    };
    const { draft, laid } = lay('deposit-invoice', 'Invoice', typed);
    expect(draft.customerId).toBe('c1');
    expect(draft.notes).toBe('Call first');
    expect(laid.kept.map((field) => field.label)).toEqual(['Notes']);
    expect(draft.lines.map((line) => line.description)).toEqual([
      'Site visit',
      'Deposit to book the work',
    ]);
    expect(takeKeptValues(draft, laid).notes).toBe('This amount is taken off the final invoice.');
  });

  it('takes the last template off when another one is picked, but not a line that was changed', () => {
    const first = lay('hours-invoice', 'Invoice');
    const [labor, ...rest] = first.draft.lines;
    const changed = {
      ...first.draft,
      lines: [{ ...labor!, quantity: 6, unitPrice: 80, manualPrice: true }, ...rest],
    };
    const second = lay('rent-invoice', 'Invoice', changed, first.laid);
    expect(second.draft.lines.map((line) => line.description)).toEqual([
      'Labor, hours',
      'Rent for June 2026',
      'Service charge for June 2026',
    ]);
    expect(second.draft.fields['payment_terms']).toBe('net_7');
    expect(second.draft.notes).toBe('');

    const none = layOrderTemplate({
      id: null,
      values: null,
      kind: 'Invoice',
      draft: lay('rent-invoice', 'Invoice').draft,
      start,
      laid: lay('rent-invoice', 'Invoice').laid,
      allowed: () => true,
    });
    expect(none.draft.fields['payment_terms']).toBe('');
  });

  it('leaves out a field the role does not see', () => {
    const { draft } = layOrderTemplate({
      id: 'x',
      values: { warehouse_id: 'w1', payment_terms: 'net_7' },
      kind: 'SalesOrder',
      draft: start,
      start,
      laid: null,
      allowed: (field) => field.key !== 'warehouse_id',
    });
    expect(draft.fields).toMatchObject({ warehouse_id: '', payment_terms: 'net_7' });
  });

  it('has one text for the terms of every document', () => {
    const values = { terms: 'Pay on delivery' };
    const options = { id: 'x', values, draft: start, start, laid: null, allowed: () => true };
    const order = layOrderTemplate({ ...options, kind: 'SalesOrder' });
    expect(order.draft.fields).toMatchObject({
      terms: 'Pay on delivery',
      terms_and_conditions: 'Pay on delivery',
    });
    expect(orderTemplateValues('SalesOrder', order.draft, 'USD', TODAY)).toEqual(values);
  });
});

describe('keeping a document as a template', () => {
  const draft: DocumentDraft = {
    ...start,
    customerId: 'c1',
    currency: 'EUR',
    discount: '15',
    notes: 'Thank you',
    fields: { due_at: '2026-07-15', invoice_date: '2026-06-03', payment_terms: 'net_30' },
    lines: [
      {
        ...newLine(),
        productId: 'p1',
        productName: 'Shirt',
        quantity: 3,
        unitPrice: 11,
        manualPrice: true,
        discount: 5,
      },
      { ...newLine(), description: 'Fitting', unitPrice: 40, manualPrice: true },
      newLine(),
    ],
  };
  const values = orderTemplateValues('Invoice', draft, 'USD', TODAY)!;

  it('leaves customer, prices and dates out until they are ticked', () => {
    expect(values['lines']).toEqual([
      { productId: 'p1', productName: 'Shirt', quantity: 3, discount: 5 },
      { description: 'Fitting', quantity: 1 },
    ]);
    expect(values['prices']).toEqual([{}, { price: 40 }]);
    expect(values).not.toHaveProperty('invoice_date');
    const fields = describeOrderTemplate(values, context);
    expect(fields.filter((field) => field.keep).map((field) => field.key)).toEqual([
      'lines',
      'payment_terms',
      'notes',
    ]);
    expect(fields.filter((field) => !field.keep).map((field) => field.key)).toEqual([
      'prices',
      'due_at',
      'customerId',
      'currency',
      'discount',
    ]);
    expect(fields.find((field) => field.key === 'customerId')?.display).toBe('Northwind');
    expect(fields.find((field) => field.key === 'due_at')?.display).toBe(
      '30 days after you use it',
    );
  });

  it('never brings back the price of a product', () => {
    const { draft: next } = layOrderTemplate({
      id: 'own',
      values: { ...values, kinds: ['Invoice'] },
      kind: 'Invoice',
      draft: start,
      start,
      laid: null,
      allowed: () => true,
      today: '2026-07-01',
    });
    expect(next.lines).toMatchObject([
      { productId: 'p1', productName: '', unitPrice: 0, manualPrice: false, discount: 5 },
      { description: 'Fitting', unitPrice: 40, manualPrice: true },
    ]);
    expect(next.fields['due_at']).toBe('2026-07-31');
  });

  it('is offered once there is something to repeat', () => {
    expect(orderTemplateValues('Invoice', { ...start, customerId: 'c1' }, 'USD')).toBeNull();
    expect(kindsFor('Invoice', draft)).toEqual(['Invoice']);
    expect(kindsFor('Invoice', { ...draft, lines: draft.lines.slice(0, 1) })).toContain(
      'Quotation',
    );
  });

  it('reads damaged lines as blank ones', () => {
    const { draft: next } = layOrderTemplate({
      id: 'own',
      values: { lines: [null, { quantity: 'x', unit: 'Box', productId: 4 }], prices: 'none' },
      kind: 'Invoice',
      draft: start,
      start,
      laid: null,
      allowed: () => true,
    });
    expect(next.lines).toMatchObject([
      { productId: '', quantity: 1, unit: null },
      { productId: '', quantity: 1, unit: null },
    ]);
  });
});
