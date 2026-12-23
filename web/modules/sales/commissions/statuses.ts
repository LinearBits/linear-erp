import type { ErpFieldOption } from '@erp/kit/entity';

/** An entry is created pending; the approve / paid / void functions reach the rest. */
export const ENTRY_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'approved', label: 'Approved', tone: 'accent', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
  { value: 'voided', label: 'Voided', tone: 'bad', selectable: false },
];

/** Sales, invoices, and what takes them back write their entries; only adjustments are entered by hand. */
export const ENTRY_TYPES: readonly ErpFieldOption[] = [
  { value: 'sale', label: 'Till sale', selectable: false },
  { value: 'invoice', label: 'Invoice', selectable: false },
  { value: 'manual', label: 'Adjustment', tone: 'accent' },
  { value: 'void_clawback', label: 'Void clawback', tone: 'warn', selectable: false },
  { value: 'return_clawback', label: 'Return clawback', tone: 'warn', selectable: false },
  { value: 'credit_clawback', label: 'Credit note clawback', tone: 'warn', selectable: false },
];

/** When an invoice earns by a rule; blank, invoices do not count. */
export const EARN_ON: readonly ErpFieldOption[] = [
  { value: 'issued', label: 'When it is issued' },
  { value: 'paid', label: 'When it is paid in full' },
];

/**
 * A rule's sales channel: the till, invoices or, left blank, both. Sales order
 * and online were offered once: a rule saved with one loads, shown as matching
 * no sales, and is never offered again (the server refuses it).
 */
export const SALES_CHANNELS: readonly ErpFieldOption[] = [
  { value: 'pos', label: 'Till (POS)' },
  { value: 'invoice', label: 'Invoices' },
  { value: 'sales_order', label: 'Sales order (matches no sales)', tone: 'bad', selectable: false },
  { value: 'online', label: 'Online (matches no sales)', tone: 'bad', selectable: false },
];

/** What paid an entry (`payment_method`). */
export const PAID_FROM: readonly ErpFieldOption[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'bank', label: 'Bank' },
  { value: 'payroll', label: 'Payroll' },
];
