import type { ErpFieldOption } from '@erp/kit/entity';

/**
 * The payment types finance records itself: receipts and supplier payments,
 * completed here when saved pending. The rest belong to the till, returns,
 * gift cards and credit refunds, which complete them themselves.
 */
export const FINANCE_PAYMENT_TYPES: ReadonlySet<string> = new Set(['receipt', 'disbursement']);

/** A pending refund of a credit balance is cancelled here; its approvers complete it. */
export const CANCELLABLE_PAYMENT_TYPES: ReadonlySet<string> = new Set([
  ...FINANCE_PAYMENT_TYPES,
  'customer_refund',
  'supplier_refund',
  'deposit_refund',
]);

/**
 * What `voidPaymentAccounting` voids: receipts, supplier payments, refunds of
 * credit, the account settlements and store credit deposits whose statement,
 * drawer and credit it reverses, and deposits on orders and their refunds. Till sales, return refunds and
 * gift cards are undone from their own records.
 */
export const VOIDABLE_PAYMENT_TYPES: ReadonlySet<string> = new Set([
  ...CANCELLABLE_PAYMENT_TYPES,
  'customer_settlement',
  'store_credit_deposit',
  'customer_deposit',
]);

export const PAYMENT_TYPES: readonly ErpFieldOption[] = [
  { value: 'receipt', label: 'Receipt' },
  { value: 'disbursement', label: 'Supplier payment' },
  { value: 'sale_payment', label: 'Till sale', selectable: false },
  { value: 'customer_settlement', label: 'Account settlement', selectable: false },
  { value: 'return_refund', label: 'Refund', selectable: false },
  { value: 'void_reversal', label: 'Void reversal', selectable: false },
  { value: 'store_credit_deposit', label: 'Store credit deposit', selectable: false },
  { value: 'customer_deposit', label: 'Deposit on an order', selectable: false },
  { value: 'deposit_refund', label: 'Deposit refund', selectable: false },
  { value: 'gift_card_load', label: 'Gift card top-up', selectable: false },
  { value: 'customer_refund', label: 'Refund to customer', selectable: false },
  { value: 'supplier_refund', label: 'Refund from supplier', selectable: false },
];

export const PAYMENT_METHODS: readonly ErpFieldOption[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'card', label: 'Card' },
  { value: 'bank_transfer', label: 'Bank transfer' },
  { value: 'check', label: 'Check' },
  { value: 'mobile_payment', label: 'Mobile payment' },
  { value: 'other', label: 'Other' },
  { value: 'store_credit', label: 'Store credit', selectable: false },
  { value: 'gift_card', label: 'Gift card', selectable: false },
];

/** `financesettings.ExpenseCategories`: each maps to an expense account in the finance settings. */
export const EXPENSE_CATEGORIES: readonly ErpFieldOption[] = [
  { value: 'rent', label: 'Rent' },
  { value: 'utilities', label: 'Utilities' },
  { value: 'supplies', label: 'Supplies' },
  { value: 'wages', label: 'Wages' },
  { value: 'marketing', label: 'Marketing' },
  { value: 'maintenance', label: 'Maintenance' },
  { value: 'transport', label: 'Transport' },
  { value: 'other', label: 'Other' },
];

const EXPENSE_CATEGORY_LABELS = new Map(EXPENSE_CATEGORIES.map((o) => [o.value, o.label]));

/** An expense category's label; a category outside the list shows as stored. */
export function expenseCategoryLabel(value: string): string {
  return EXPENSE_CATEGORY_LABELS.get(value) ?? value;
}
