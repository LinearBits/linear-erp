import type { ErpFieldOption } from '@erp/kit/entity';

/** An entry is created pending; the approve / paid / void functions reach the rest. */
export const ENTRY_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'approved', label: 'Approved', tone: 'accent', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
  { value: 'voided', label: 'Voided', tone: 'bad', selectable: false },
];

/** Sales, voids, and returns write their entries; only adjustments are entered by hand. */
export const ENTRY_TYPES: readonly ErpFieldOption[] = [
  { value: 'sale', label: 'Sale', selectable: false },
  { value: 'manual', label: 'Adjustment', tone: 'accent' },
  { value: 'void_clawback', label: 'Void clawback', tone: 'warn', selectable: false },
  { value: 'return_clawback', label: 'Return clawback', tone: 'warn', selectable: false },
];

/**
 * A rule's sales channel. Every sale is rung up at the till, so a rule pays
 * on POS or, left blank, on any channel. Sales order and online were offered
 * once: a rule saved with one loads, shown as matching no sales, and is
 * never offered again (the server refuses it).
 */
export const SALES_CHANNELS: readonly ErpFieldOption[] = [
  { value: 'pos', label: 'POS' },
  { value: 'sales_order', label: 'Sales order (matches no sales)', tone: 'bad', selectable: false },
  { value: 'online', label: 'Online (matches no sales)', tone: 'bad', selectable: false },
];
