import type { ErpEntityAction, ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { callForRecord, costCenterAction, saveStatus } from '@erp/components/entityActions';
import { callErpFunction } from '@erp-platform/api/client';

/** Quotation steps: the statuses are ordinary saves, conversion is a server function. */
export const QUOTATION_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'send',
    label: 'Mark sent',
    from: ['draft'],
    run: saveStatus('Quotation', 'sent'),
    done: 'Quotation marked as sent',
  },
  {
    id: 'accept',
    label: 'Mark accepted',
    from: ['sent'],
    run: saveStatus('Quotation', 'accepted'),
    done: 'Quotation accepted',
  },
  {
    id: 'reject',
    label: 'Mark rejected',
    from: ['sent'],
    run: saveStatus('Quotation', 'rejected'),
    done: 'Quotation rejected',
  },
  {
    id: 'expire',
    label: 'Mark expired',
    from: ['sent'],
    run: saveStatus('Quotation', 'expired'),
    done: 'Quotation expired',
  },
  {
    id: 'convert',
    label: 'Convert to order',
    from: ['accepted'],
    confirm: 'Creates a sales order at the quoted prices and marks the quotation as converted.',
    run: callForRecord('convertQuotation', { idKey: 'quotation_id' }),
    done: 'Quotation converted to a sales order',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['draft', 'sent', 'accepted'],
    danger: true,
    confirm: 'A cancelled quotation cannot be sent or converted again.',
    run: saveStatus('Quotation', 'cancelled'),
    done: 'Quotation cancelled',
  },
];

export const SHIP_FROM_WAREHOUSE: ErpEntityField = {
  key: 'warehouse_id',
  label: 'Ship-from warehouse',
  type: 'ref',
  refEntity: 'Warehouse',
  placeholder: 'Search warehouses',
  hint: 'Leave blank for non-stock items or to use the default or only active warehouse.',
};

export const SALES_ORDER_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'confirm',
    label: 'Confirm',
    from: ['pending'],
    confirm:
      "Its lines and prices can no longer be edited. An order past the customer's credit limit, discount limit or minimum prices is sent for approval instead.",
    run: saveStatus('SalesOrder', 'confirmed'),
    done: 'Sales order confirmed',
  },
  {
    id: 'process',
    label: 'Start processing',
    from: ['confirmed'],
    run: saveStatus('SalesOrder', 'processing'),
    done: 'Sales order in processing',
  },
  {
    id: 'invoice',
    label: 'Create invoice',
    from: ['confirmed', 'processing'],
    permission: 'invoices:create',
    confirm:
      'Invoices everything the order still has open. Uses the default or only active warehouse for stock items. Open the order to choose a different warehouse, or use Invoice part for some of it.',
    run: (record, input) => {
      const warehouse = typeof input.value === 'string' ? input.value.trim() : '';
      return callErpFunction('invoiceSalesOrder', {
        sales_order_id: record.id,
        ...(warehouse ? { warehouse_id: warehouse } : {}),
      });
    },
    done: 'Invoice created for the order',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['pending', 'pending_approval', 'confirmed', 'processing'],
    danger: true,
    confirm: 'A cancelled order cannot be reopened.',
    run: saveStatus('SalesOrder', 'cancelled'),
    done: 'Sales order cancelled',
  },
];

const DELIVERY_ID = { idKey: 'delivery_id' } as const;

/** A delivery's steps. Sending takes its goods out of stock; cancelling puts them back. */
export const SALES_DELIVERY_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'send',
    label: 'Mark sent',
    from: ['draft'],
    confirm:
      'Takes the goods out of stock and counts them as delivered on the order. Its lines can no longer change.',
    run: callForRecord('dispatchSalesDelivery', DELIVERY_ID),
    done: 'Delivery sent',
  },
  {
    id: 'received',
    label: 'Mark received',
    from: ['dispatched'],
    input: {
      key: 'received_by',
      label: 'Received by',
      type: 'text',
      placeholder: 'Who signed for it',
    },
    run: (record, input) =>
      callErpFunction('confirmSalesDelivery', {
        delivery_id: record.id,
        received_by: typeof input.value === 'string' ? input.value.trim() : '',
      }),
    done: 'Delivery received',
  },
  {
    id: 'discard',
    label: 'Cancel',
    from: ['draft'],
    danger: true,
    confirm: 'The goods stay in stock and the order can be delivered again.',
    run: callForRecord('cancelSalesDelivery', DELIVERY_ID),
    done: 'Pick list cancelled',
  },
  {
    id: 'cancel',
    label: 'Cancel delivery',
    from: ['dispatched', 'delivered'],
    danger: true,
    confirm: 'Puts its goods back in stock and back on the order, to be delivered again.',
    reason: { label: 'Why is it cancelled?', required: true },
    run: callForRecord('cancelSalesDelivery', DELIVERY_ID),
    done: 'Delivery cancelled',
  },
];

/** Issuing and cancelling are status saves the server journals; payments set the rest. */
export const INVOICE_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'issue',
    label: 'Issue',
    from: ['draft'],
    confirm:
      'Issuing numbers the invoice, takes its goods out of stock, and adds the total to what the customer owes. It cannot go back to draft.',
    run: saveStatus('Invoice', 'sent'),
    done: 'Invoice issued',
  },
  costCenterAction('Invoice'),
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['draft', 'sent'],
    danger: true,
    confirm:
      'Cancelling reverses its journal entry and returns its goods to stock. It cannot be reopened.',
    run: saveStatus('Invoice', 'cancelled'),
    done: 'Invoice cancelled',
  },
];

/**
 * The `applyCreditNote` key for applying this credit note, as last read, to
 * an invoice. A retry of the same apply (a double click, a response lost on
 * the way back) sends the same key and gets the first application back; once
 * the note changes (`updated_at`), a new apply gets a new key.
 */
export function creditNoteApplyKey(note: ErpRecord, invoiceId: string): string {
  const seen = note['updated_at'] ?? note['version'] ?? '';
  return `credit-note-apply:${note.id}:${invoiceId}:${String(seen)}`;
}

export const CREDIT_NOTE_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'issue',
    label: 'Issue',
    from: ['draft'],
    confirm:
      'Issuing numbers the credit note and posts the credit to the customer account. It cannot go back to draft.',
    run: saveStatus('Invoice', 'sent'),
    done: 'Credit note issued',
  },
  {
    id: 'apply',
    label: 'Apply to invoice',
    from: ['sent', 'partially_paid'],
    permission: 'invoices:edit',
    input: {
      key: 'invoice_id',
      label: 'Sales invoice',
      type: 'ref',
      refEntity: 'Invoice',
      required: true,
      placeholder: 'Select open sales invoice',
    },
    // No amount: the server applies what the credit note has left, up to
    // what the invoice still owes (a note larger than the balance would be
    // refused in full).
    run: (record, input) => {
      const invoiceId = typeof input.value === 'string' ? input.value.trim() : '';
      return callErpFunction('applyCreditNote', {
        credit_note_id: record.id,
        invoice_id: invoiceId,
        idempotency_key: creditNoteApplyKey(record, invoiceId),
      });
    },
    done: 'Credit note applied to invoice',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['draft', 'sent', 'partially_paid', 'paid'],
    danger: true,
    confirm:
      'Cancelling gives back any invoices it was applied to, reverses the credit note journal entry, and cannot be reopened.',
    run: saveStatus('Invoice', 'cancelled'),
    done: 'Credit note cancelled',
  },
];
