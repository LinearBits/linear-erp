/**
 * Drill-down links from finance reports to the screens that hold the
 * records: `?record=<id>` opens a record on its entity screen.
 */
import { erpModulePath } from '@erp/erpPaths';
import type { OpenItem } from './aging';

function withQuery(path: string, query: Readonly<Record<string, string | undefined>>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) if (value) params.set(key, value);
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

export function financePath(
  sub: string,
  query: Readonly<Record<string, string | undefined>> = {},
): string {
  return withQuery(erpModulePath('finance', sub), query);
}

export function recordPath(moduleId: string, surfaceId: string, id: string): string {
  return withQuery(erpModulePath(moduleId, surfaceId), { record: id });
}

/** The page that enters a supplier's credit against one of their bills. */
export function supplierCreditPath(billId: string): string {
  return financePath('supplier-credit', { bill: billId });
}

/** One account's ledger with a running balance over a period. */
export function accountLedgerPath(accountId: string, from?: string, to?: string): string {
  return financePath('account-ledger', { account: accountId, from, to });
}

/**
 * The trial balance over a window. An empty `from` stays in the link
 * (`?from=`), so it reads from the first posting rather than the year start.
 */
export function trialBalancePath(from: string, to: string): string {
  return `${erpModulePath('finance', 'trial-balance')}?${new URLSearchParams({ from, to }).toString()}`;
}

/** A journal's lines and the document that posted it. */
export function journalPath(journalId: string): string {
  return financePath('journal-entry', { id: journalId });
}

/** Where a form opened from an unmatched statement line returns: the reconciliation it left. */
export function reconciliationReturnPath(params: URLSearchParams): string | null {
  const query = params.get('reconcile');
  return query === null ? null : `${financePath('bank-reconciliation')}?${query}`;
}

/** The screen that shows an open item's document or payment. */
export function openItemPath(item: Pick<OpenItem, 'kind' | 'type' | 'id'>): string {
  if (item.kind === 'payment') return recordPath('finance', 'payments', item.id);
  switch (item.type) {
    case 'sales':
      return recordPath('sales', 'invoices', item.id);
    case 'credit_note':
      return recordPath('sales', 'credit-notes', item.id);
    case 'purchase_credit_note':
      return recordPath('finance', 'supplier-credits', item.id);
    default:
      return recordPath('finance', 'bills', item.id);
  }
}

/**
 * The record-payment form, filled in for an open invoice or bill. The open
 * amount is entered in the currency of the document being settled.
 */
export function recordPaymentPath(
  side: 'receivable' | 'payable',
  item?:
    | (Pick<OpenItem, 'id' | 'party_id' | 'amount'> &
        Partial<Pick<OpenItem, 'foreign_amount' | 'currency'>>)
    | undefined,
): string {
  const documentAmount = item?.foreign_amount ?? item?.amount;
  const amount = item?.currency || documentAmount === item?.amount ? documentAmount : undefined;
  return financePath('record-payment', {
    kind: side === 'receivable' ? 'receipt' : 'disbursement',
    party: item?.party_id,
    invoice: item?.id,
    amount: amount !== undefined && amount > 0 ? String(amount) : undefined,
    currency: item?.currency,
  });
}
