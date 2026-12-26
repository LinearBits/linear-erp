import { saveStatus } from '@erp/components/entityActions';
import { callErpFunction } from '@erp-platform/api/client';
import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import { billItemsField } from '../lib/billItemsField';
import { recordPath, supplierCreditPath } from '../lib/links';

const text = (record: ErpRecord, key: string) => {
  const value = record[key];
  return typeof value === 'string' ? value : '';
};

/**
 * What suppliers have credited: an Invoice with `invoice_type:
 * purchase_credit_note`. A return of billed goods leaves a draft here to
 * issue; New enters a credit against a bill. Issuing one takes it off the bill
 * and then the supplier's other open bills.
 */
export const supplierCreditsSurface = defineEntitySurface({
  id: 'supplier-credits',
  entity: 'Invoice',
  title: 'Supplier credit notes',
  noun: 'Supplier credit note',
  createPage: 'supplier-credit',
  description:
    'Credits from suppliers for goods sent back, price corrections and rebates. A draft lowers nothing until it is issued.',
  resource: 'invoice',
  titleField: 'invoice_number',
  defaultSort: '-created_at',
  searchFields: ['invoice_number', 'supplier_name', 'supplier_invoice_ref'],
  baseFilter: { invoice_type: 'purchase_credit_note' },
  statusTabs: ['draft', 'sent', 'partially_paid', 'paid'],
  initialStatus: '',
  actions: [
    {
      id: 'issue',
      label: 'Issue',
      from: ['draft'],
      confirm:
        'Issuing numbers the credit note, lowers what is owed to the supplier and settles their open bills with it. It cannot go back to draft.',
      run: saveStatus('Invoice', 'sent'),
      done: 'Supplier credit note issued',
    },
    {
      id: 'apply',
      label: 'Apply to a bill',
      from: ['sent', 'partially_paid'],
      input: {
        key: 'invoice_id',
        label: 'Open bill of this supplier',
        type: 'ref',
        refEntity: 'Invoice',
        refFilter: { invoice_type: 'purchase' },
        required: true,
      },
      // No amount: the server applies what the credit has left, up to what
      // the bill still owes.
      run: (record, input) =>
        callErpFunction('applyCreditNote', {
          credit_note_id: record.id,
          invoice_id: input.value,
          idempotency_key: `supplier-credit:${String(record.id)}:${String(input.value)}:${String(record['balance_due'])}`,
        }),
      done: 'Credit applied to the bill',
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['draft', 'sent', 'partially_paid', 'paid'],
      danger: true,
      confirm:
        'Cancelling gives the bills it settled their open amount back and reverses its journal entry. It cannot be reopened.',
      run: saveStatus('Invoice', 'cancelled'),
      done: 'Supplier credit note cancelled',
    },
  ],
  fields: [
    { key: 'invoice_number', label: 'Credit note', type: 'text', column: true },
    { key: 'supplier_name', label: 'Supplier', type: 'text', column: true },
    { key: 'invoice_date', label: 'Date', type: 'date', column: true },
    { key: 'reference', label: 'For', type: 'text', column: true },
    { key: 'total', label: 'Total', type: 'money', column: true },
    { key: 'balance_due', label: 'Not used yet', type: 'money', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'draft', label: 'Draft', tone: 'warn' },
        { value: 'sent', label: 'Issued', tone: 'accent' },
        { value: 'partially_paid', label: 'Partly used', tone: 'accent' },
        { value: 'paid', label: 'Used', tone: 'good' },
        { value: 'voided', label: 'Voided', tone: 'bad' },
        { value: 'cancelled', label: 'Cancelled' },
      ],
    },
    withFieldLink(
      { key: 'credited_invoice_id', label: 'Credits bill', type: 'text', column: false },
      (record) =>
        text(record, 'credited_invoice_id')
          ? {
              to: recordPath('finance', 'bills', text(record, 'credited_invoice_id')),
              label: 'Open the bill',
            }
          : null,
    ),
    {
      key: 'supplier_id',
      label: 'Supplier record',
      type: 'ref',
      refEntity: 'Vendor',
      column: false,
    },
    { key: 'supplier_invoice_ref', label: 'Supplier’s number', type: 'text', column: false },
    billItemsField,
    { key: 'tax', label: 'Tax', type: 'money', column: false },
    { key: 'currency', label: 'Currency', type: 'text', column: false },
    { key: 'notes', label: 'Reason', type: 'longtext', column: false },
  ],
});

/**
 * On a bill's detail, the way to enter a credit against it. A bill credits
 * nothing itself, so the field holds only the link, once the bill is issued.
 */
export const billCreditField = withFieldLink(
  { key: 'credited_invoice_id', label: 'Supplier credit', type: 'text', column: false },
  (record) =>
    ['sent', 'partially_paid', 'paid', 'overdue'].includes(text(record, 'status'))
      ? { to: supplierCreditPath(String(record.id)), label: 'Enter a credit note' }
      : null,
);
