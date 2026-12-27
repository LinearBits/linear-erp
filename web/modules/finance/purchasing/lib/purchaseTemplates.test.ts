import { describe, expect, it } from 'vitest';
import { ORDER_STARTS, REQUEST_STARTS, RFQ_STARTS } from './purchaseTemplateList';
import {
  describePurchaseTemplate,
  layPurchaseTemplate,
  ORDER_FIELDS,
  purchaseTemplateElsewhere,
  purchaseTemplateRows,
  purchaseTemplateValues,
  REQUEST_FIELDS,
  RFQ_FIELDS,
} from './purchaseTemplates';

const TODAY = '2026-06-15';

describe('purchases to start from', () => {
  it.each([
    ['orders', ORDER_STARTS, ORDER_FIELDS],
    ['requests for quotation', RFQ_STARTS, RFQ_FIELDS],
    ['requests', REQUEST_STARTS, REQUEST_FIELDS],
  ] as const)('%s name fields of their page and leave no day to work out', (_, starts, fields) => {
    const known = new Map(fields.map((field) => [field.key, field]));
    for (const { id, payload } of starts) {
      for (const [key, value] of Object.entries(payload)) {
        const field = known.get(key);
        expect(field, `${id}: ${key}`).toBeDefined();
        if (field?.options)
          expect(
            field.options.map((option) => option.value),
            id,
          ).toContain(value);
      }
      const { form } = layPurchaseTemplate({
        id,
        values: payload,
        fields,
        form: Object.fromEntries(fields.map((field) => [field.key, ''])),
        laid: null,
        today: TODAY,
      });
      expect(JSON.stringify(form), id).not.toMatch(/@|\{\{/);
    }
    expect(new Set(starts.map((item) => item.id)).size).toBe(starts.length);
  });
});

it('leaves the terms of a purchase order to the supplier', () => {
  expect(ORDER_STARTS.filter(({ payload }) => 'terms' in payload)).toEqual([]);
});

describe('keeping a purchase as a template', () => {
  const values = purchaseTemplateValues(
    ORDER_FIELDS,
    {
      supplier: 's1',
      expected: '2026-06-29',
      terms: 'net_30',
      warehouse: 'w1',
      address: '',
      notes: ' Call first ',
    },
    [
      { product: 'p1', variant: 'v1', quantity: '4', unit: 'Case' },
      { product: '', variant: '', quantity: '1', unit: '' },
    ],
    TODAY,
  )!;

  it('leaves the supplier and the day out until they are ticked, and never has a price', () => {
    expect(values).toEqual({
      lines: [{ product: 'p1', variant: 'v1', quantity: '4', unit: 'Case' }],
      supplier: 's1',
      expected: '@today+14d',
      terms: 'net_30',
      warehouse: 'w1',
      notes: 'Call first',
    });
    const refLabels = new Map([
      ['p1', 'Paper'],
      ['w1', 'Main store'],
    ]);
    const fields = describePurchaseTemplate(ORDER_FIELDS)(values, {
      refLabels,
      fallbackCurrency: 'USD',
    });
    expect(fields.filter((field) => field.keep).map((f) => [f.label, f.display])).toEqual([
      ['1 line', 'Paper'],
      ['Payment terms', 'Net 30'],
      ['Warehouse', 'Main store'],
      ['Notes for the supplier', 'Call first'],
    ]);
    expect(fields.filter((field) => !field.keep).map((f) => f.key)).toEqual([
      'supplier',
      'expected',
    ]);
    expect(purchaseTemplateRows(values)).toContainEqual({ product: 'p1' });
  });

  it('keeps the month and the days of the template it started from moving', () => {
    const lay = (starts: typeof ORDER_STARTS, id: string, fields: typeof ORDER_FIELDS) =>
      layPurchaseTemplate({
        id,
        values: starts.find((item) => item.id === id)!.payload,
        fields,
        form: Object.fromEntries(fields.map((field) => [field.key, ''])),
        laid: null,
        today: TODAY,
      });
    const { form, laid } = lay(ORDER_STARTS, 'monthly-order', ORDER_FIELDS);
    expect(form['notes']).toContain('Monthly order for July 2026');
    expect(purchaseTemplateValues(ORDER_FIELDS, form, [], TODAY, laid)).toMatchObject({
      expected: '@monthStart+1m',
      notes: expect.stringContaining('Monthly order for {{@month+1m}}') as string,
    });
    const typed = { ...form, expected: '2026-06-22', notes: 'Call first' };
    expect(purchaseTemplateValues(ORDER_FIELDS, typed, [], TODAY, laid)).toEqual({
      expected: '@today+7d',
      notes: 'Call first',
    });
    const rfq = lay(RFQ_STARTS, 'compare-prices', RFQ_FIELDS);
    expect(purchaseTemplateValues(RFQ_FIELDS, rfq.form, [], TODAY, rfq.laid)).toMatchObject({
      title: 'Price comparison, {{@month}}',
    });
  });

  it('starts nothing of this company in another one', () => {
    expect(purchaseTemplateElsewhere({ ...values, address: '4 River Road' })).toEqual({
      expected: '@today+14d',
      terms: 'net_30',
      notes: 'Call first',
    });
    const products = { lines: values['lines'], supplier: 's1', suppliers: ['s1'] };
    expect(purchaseTemplateElsewhere(products)).toBeNull();
  });

  it('keeps the asked suppliers of an RFQ as a list', () => {
    const form = { title: 'Paper', due: '', description: '', suppliers: 's1,s2' };
    const rfq = purchaseTemplateValues(RFQ_FIELDS, form, [], TODAY)!;
    expect(rfq).toEqual({ title: 'Paper', suppliers: ['s1', 's2'] });
    const blank = { title: '', due: '', description: '', suppliers: '' };
    const laid = layPurchaseTemplate({
      id: 'own',
      values: rfq,
      fields: RFQ_FIELDS,
      form: blank,
      laid: null,
    });
    expect(laid.form['suppliers']).toBe('s1,s2');
    expect(purchaseTemplateValues(RFQ_FIELDS, { ...blank, suppliers: 's1' }, [])).toBeNull();
  });
});
