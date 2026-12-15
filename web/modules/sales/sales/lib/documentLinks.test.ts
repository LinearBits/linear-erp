import { describe, expect, it } from 'vitest';
import { linkedRecordNumber, linkedRecordPath, linkQueries } from './documentLinks';

describe('linked sales documents', () => {
  it('asks nothing of a record without an id', () => {
    expect(linkQueries('order', { quotation_id: 'q' })).toEqual([]);
  });

  it('reads an order’s quotation by id and its invoices by filter', () => {
    expect(linkQueries('order', { id: 'o', quotation_id: 'q' })).toEqual([
      { id: 'quotation', label: 'Quotation', entity: 'Quotation', byId: 'q' },
      {
        id: 'invoices',
        label: 'Invoices',
        entity: 'Invoice',
        filter: { sales_order_id: 'o', invoice_type: 'sales' },
      },
    ]);
  });

  it('opens sales documents on their page and returns in their list', () => {
    expect(linkedRecordPath('Quotation', { id: 'q 1' })).toBe('/erp/sales/quotation?id=q%201');
    expect(linkedRecordPath('SalesOrder', { id: 'o' })).toBe('/erp/sales/order?id=o');
    expect(linkedRecordPath('Invoice', { id: 'c', invoice_type: 'credit_note' })).toBe(
      '/erp/sales/credit-note?id=c',
    );
    expect(linkedRecordPath('Return', { id: 'r' })).toBe('/erp/returns/refunds?record=r');
  });

  it('names a linked record by its own number, or Draft', () => {
    expect(linkedRecordNumber('SalesOrder', { order_number: 'SO-9' })).toBe('SO-9');
    expect(linkedRecordNumber('Return', { return_number: ' R-2 ' })).toBe('R-2');
    expect(linkedRecordNumber('Invoice', {})).toBe('Draft');
  });
});
