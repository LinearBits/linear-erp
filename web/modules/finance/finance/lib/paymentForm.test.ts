import { describe, expect, it } from 'vitest';
import { documentField, partyField, sameDraft } from './paymentForm';

describe('payment form', () => {
  it('asks for the customer on a receipt and the supplier on a disbursement', () => {
    expect(partyField('receipt')).toMatchObject({ key: 'customer_id', refEntity: 'Customer' });
    expect(partyField('disbursement')).toMatchObject({ key: 'supplier_id', refEntity: 'Vendor' });
  });

  it('names the document a payment settles by its kind', () => {
    const invoice = documentField('receipt');
    const bill = documentField('disbursement');
    expect(invoice).toMatchObject({ key: 'reference_id', type: 'ref', refEntity: 'Invoice' });
    expect(invoice.label).toBe('Invoice it pays');
    expect(bill.key).toBe('reference_id');
    expect(bill.label).toBe('Bill it pays');
    expect(bill.hint).not.toBe(invoice.hint);
  });

  it('compares drafts as trimmed text with a missing key read as empty', () => {
    expect(sameDraft({ amount: ' 50 ' }, { amount: '50' })).toBe(true);
    expect(sameDraft({ amount: '' }, {})).toBe(true);
    expect(sameDraft({}, { amount: '  ' })).toBe(true);
    expect(sameDraft({ amount: '50' }, { amount: '60' })).toBe(false);
    expect(sameDraft({}, { status: 'pending' })).toBe(false);
  });
});
