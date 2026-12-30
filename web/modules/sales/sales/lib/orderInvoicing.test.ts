import { describe, expect, it } from 'vitest';
import {
  checkPartDraft,
  deliveredPartDraft,
  fullPartDraft,
  hasOpenLines,
  orderInvoiceLines,
  partInvoiceRequest,
} from './orderInvoicing';

const order = {
  id: 'so-1',
  items: [
    { product_name: 'Bolt', quantity: 4, invoiced_quantity: 1 },
    { description: 'Setup', quantity: 1, invoiced_quantity: 1 },
  ],
};

describe('order invoicing', () => {
  it('keeps fractional quantities at the precision used for deliveries', () => {
    const lines = orderInvoiceLines({ items: [{ quantity: 0.3, invoiced_quantity: 0.1 }] });
    expect(fullPartDraft(lines)).toEqual({ 0: '0.2' });
    expect(partInvoiceRequest('so-1', lines, fullPartDraft(lines))['lines']).toEqual([
      { line: 0, quantity: 0.2 },
    ]);
  });

  it('shows what each line has left to invoice', () => {
    const lines = orderInvoiceLines(order);
    expect(lines.map((l) => [l.name, l.ordered, l.invoiced, l.open])).toEqual([
      ['Bolt', 4, 1, 3],
      ['Setup', 1, 1, 0],
    ]);
    expect(hasOpenLines(lines)).toBe(true);
    expect(fullPartDraft(lines)).toEqual({ 0: '3', 1: '' });
  });

  it('refuses more than is open and an empty draft', () => {
    const lines = orderInvoiceLines(order);
    expect(checkPartDraft(lines, { 0: '4' }).lineErrors[0]).toBe('Only 3 left to invoice.');
    expect(checkPartDraft(lines, { 0: '-1' }).lineErrors[0]).toBe('Enter a quantity of 0 or more.');
    expect(checkPartDraft(lines, { 0: '0' }).formError).toBe(
      'Enter a quantity on at least one line.',
    );
    expect(checkPartDraft(lines, { 0: '2' })).toEqual({ lineErrors: {}, formError: null });
  });

  it('asks for the picked quantities only', () => {
    const lines = orderInvoiceLines(order);
    expect(partInvoiceRequest('so-1', lines, { 0: '2', 1: '' }, 'wh-1')).toEqual({
      sales_order_id: 'so-1',
      lines: [{ line: 0, quantity: 2 }],
      warehouse_id: 'wh-1',
    });
  });

  it('starts from what was delivered and not invoiced', () => {
    const lines = orderInvoiceLines({
      items: [
        {
          quantity: 10,
          invoiced_quantity: 2,
          delivered_quantity: 6,
          delivered_invoiced_quantity: 2,
        },
        { quantity: 3 },
      ],
    });
    expect(lines.map((l) => l.delivered)).toEqual([4, 0]);
    expect(deliveredPartDraft(lines)).toEqual({ 0: '4', 1: '' });
    expect(checkPartDraft(lines, { 0: '9' }, 'deliver').lineErrors[0]).toBe(
      'Only 8 left to deliver.',
    );
  });
});
