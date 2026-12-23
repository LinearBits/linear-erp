import type { ErpFieldOption } from '@erp/kit/entity';

/**
 * Sales document statuses (the `quotations`, `sales_orders`, `invoices` status
 * checks). `selectable: false` marks states only the server reaches: payments,
 * conversions, credit-limit approval.
 */

export const QUOTATION_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'sent', label: 'Sent', tone: 'accent' },
  { value: 'accepted', label: 'Accepted', tone: 'good' },
  { value: 'rejected', label: 'Rejected', tone: 'bad' },
  { value: 'expired', label: 'Expired', tone: 'warn' },
  { value: 'converted', label: 'Converted', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const SALES_ORDER_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'pending_approval', label: 'Awaiting approval', tone: 'warn', selectable: false },
  { value: 'confirmed', label: 'Confirmed', tone: 'accent' },
  { value: 'processing', label: 'Processing', tone: 'accent' },
  { value: 'invoiced', label: 'Invoiced', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

/** The server moves a delivery: a pick list is sent, received, or cancelled. */
export const SALES_DELIVERY_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Pick list', tone: 'neutral', selectable: false },
  { value: 'dispatched', label: 'Sent', tone: 'accent', selectable: false },
  { value: 'delivered', label: 'Received', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];

export const INVOICE_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'sent', label: 'Issued', tone: 'accent' },
  { value: 'partially_paid', label: 'Partly paid', tone: 'warn', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
  { value: 'overdue', label: 'Overdue', tone: 'bad', selectable: false },
  { value: 'voided', label: 'Voided', tone: 'bad', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

/**
 * Where an invoice booked by another system came from (`invoices.external_source`):
 * Linear Learn's Stripe charges and refunds land in the platform company.
 */
export const INVOICE_SOURCES: readonly ErpFieldOption[] = [
  {
    value: 'linear_learn_stripe',
    label: 'Linear Learn · Stripe',
    tone: 'accent',
    selectable: false,
  },
];

/** A credit note is never paid: once it has credited its invoice it is applied. */
export const CREDIT_NOTE_STATUSES: readonly ErpFieldOption[] = INVOICE_STATUSES.map((option) =>
  option.value === 'paid' ? { ...option, label: 'Applied' } : option,
);
