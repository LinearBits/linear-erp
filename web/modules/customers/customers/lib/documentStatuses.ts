import type { ErpFieldOption } from '@erp/kit/entity';

/**
 * How the profile labels the statuses of a customer's documents. These are
 * the sales, POS, and help-desk modules' status sets; a module never imports
 * another, so the profile keeps its own labels for them.
 */

export const ORDER_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'pending_approval', label: 'Awaiting approval', tone: 'warn' },
  { value: 'confirmed', label: 'Confirmed', tone: 'accent' },
  { value: 'processing', label: 'Processing', tone: 'accent' },
  { value: 'invoiced', label: 'Invoiced', tone: 'good' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const INVOICE_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'sent', label: 'Issued', tone: 'accent' },
  { value: 'partially_paid', label: 'Partly paid', tone: 'warn' },
  { value: 'paid', label: 'Paid', tone: 'good' },
  { value: 'overdue', label: 'Overdue', tone: 'bad' },
  { value: 'voided', label: 'Voided', tone: 'bad' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const QUOTATION_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'sent', label: 'Sent', tone: 'accent' },
  { value: 'accepted', label: 'Accepted', tone: 'good' },
  { value: 'rejected', label: 'Rejected', tone: 'bad' },
  { value: 'expired', label: 'Expired', tone: 'warn' },
  { value: 'converted', label: 'Converted', tone: 'good' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const SALE_STATUSES: readonly ErpFieldOption[] = [
  { value: 'completed', label: 'Completed', tone: 'good' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
  { value: 'voided', label: 'Voided', tone: 'neutral' },
  { value: 'refunded', label: 'Refunded', tone: 'accent' },
  { value: 'partially_refunded', label: 'Partly refunded', tone: 'accent' },
];

export const TICKET_STATUSES: readonly ErpFieldOption[] = [
  { value: 'open', label: 'Open', tone: 'accent' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'resolved', label: 'Resolved', tone: 'good' },
  { value: 'closed', label: 'Closed', tone: 'neutral' },
];

export const SUBSCRIPTION_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'paused', label: 'Paused', tone: 'neutral' },
  { value: 'overdue', label: 'Overdue', tone: 'bad' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const MEMBER_STATUSES: readonly ErpFieldOption[] = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' },
  { value: 'suspended', label: 'Suspended', tone: 'bad' },
];

/** A status's option in `options`, or a plain one for a value the list does not know. */
export function optionFor(options: readonly ErpFieldOption[], value: unknown): ErpFieldOption {
  const status = String(value ?? '').toLowerCase();
  return (
    options.find((option) => option.value === status) ?? {
      value: status,
      label: status ? status.replace(/_/g, ' ') : '—',
      tone: 'neutral',
    }
  );
}
