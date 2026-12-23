/**
 * The document behind a journal or ledger line (`reference_type` +
 * `reference_id`, written by the module that posted it), as a link to the
 * screen that holds it. Modules are reached by URL only.
 */
import { erpModulePath } from '@erp/erpPaths';

interface SourceTarget {
  readonly module: string;
  readonly surface: string;
  readonly noun: string;
}

const TARGETS: Readonly<Record<string, SourceTarget>> = {
  sale: { module: 'pos', surface: 'sales', noun: 'Sale' },
  invoice: { module: 'sales', surface: 'invoices', noun: 'Invoice' },
  return: { module: 'returns', surface: 'refunds', noun: 'Return' },
  goods_receipt: { module: 'inventory', surface: 'receipts', noun: 'Goods receipt' },
  stock_adjustment: { module: 'inventory', surface: 'adjustments', noun: 'Stock adjustment' },
  payroll_run: { module: 'payroll', surface: 'runs', noun: 'Payroll run' },
  payment: { module: 'finance', surface: 'payments', noun: 'Payment' },
  payment_void: { module: 'finance', surface: 'payments', noun: 'Voided payment' },
  fund_transfer: { module: 'finance', surface: 'transfers', noun: 'Transfer' },
  expense: { module: 'finance', surface: 'expenses', noun: 'Expense' },
  fixed_asset: { module: 'assets', surface: 'register', noun: 'Fixed asset' },
  depreciation_entry: { module: 'assets', surface: 'depreciation', noun: 'Depreciation' },
  commission_entry: { module: 'commissions', surface: 'entries', noun: 'Commission' },
  sales_delivery: { module: 'sales', surface: 'deliveries', noun: 'Delivery' },
  sales_delivery_return: { module: 'sales', surface: 'deliveries', noun: 'Cancelled delivery' },
  sales_order: { module: 'sales', surface: 'orders', noun: 'Sales order' },
  customer: { module: 'customers', surface: 'directory', noun: 'Customer' },
};

export interface SourceLink {
  readonly label: string;
  readonly to: string;
}

const clean = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/**
 * The link to a posting's source document, or null when it has none (a manual
 * journal) or no screen shows it. A journal reference opens that journal.
 */
export function sourceDocumentLink(
  referenceType: unknown,
  referenceId: unknown,
): SourceLink | null {
  const type = clean(referenceType).toLowerCase();
  const id = clean(referenceId);
  if (!type || !id || type === 'manual') return null;
  if (type === 'journal') {
    return {
      label: 'Journal',
      to: `${erpModulePath('finance', 'journal-entry')}?id=${encodeURIComponent(id)}`,
    };
  }
  if (type === 'opening_balance') {
    return { label: 'Opening balances', to: erpModulePath('finance', 'opening-balances') };
  }
  if (type === 'intercompany_payment') {
    return {
      label: 'Payment between companies',
      to: erpModulePath('finance', 'between-companies'),
    };
  }
  const target = TARGETS[type];
  if (!target) return null;
  return {
    label: target.noun,
    to: `${erpModulePath(target.module, target.surface)}?record=${encodeURIComponent(id)}`,
  };
}
