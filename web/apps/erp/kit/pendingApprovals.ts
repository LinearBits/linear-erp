import { erpModulePath } from '@erp/erpPaths';
import { PENDING_APPROVAL_FIELD, type PendingApproval } from './actionRules';
import type { ErpRecord } from './entity';

/**
 * Records waiting for an approval request (`getPendingApprovals`): which
 * entity each approval record type is about, the server's answer, and where
 * the request is decided.
 */

/** The approval record types (`approvalchain.Record*`) of each entity a request can be about. */
const APPROVAL_RECORD_TYPES: Readonly<Record<string, string | readonly string[]>> = {
  PurchaseOrder: 'purchase_order',
  Expense: 'expense',
  LeaveRequest: 'leave_request',
  PayrollRun: 'payroll_run',
  StockCount: 'stock_count',
  StockAdjustment: 'stock_adjustment',
  Timesheet: 'timesheet',
  SalesOrder: 'sales_order',
  Customer: 'customer_credit_limit',
  JournalEntry: 'journal_entry',
  Budget: 'budget',
  Invoice: 'supplier_bill',
  // A disbursement or a supplier's refund waits on the supplier payment chain,
  // a refund to a customer on its own.
  Payment: ['supplier_payment', 'customer_refund'],
};

const NO_RECORD_TYPES: readonly string[] = [];

/** The approval record types of `entity`'s rows; empty when no request is about them. */
export function approvalRecordTypes(entity: string): readonly string[] {
  const types = APPROVAL_RECORD_TYPES[entity];
  if (types === undefined) return NO_RECORD_TYPES;
  return typeof types === 'string' ? [types] : types;
}

/** How many records one `getPendingApprovals` call answers (the server's cap). */
export const PENDING_APPROVALS_BATCH = 100;

/** The `getPendingApprovals` answer, by record id. */
export function readPendingApprovals(payload: unknown): Map<string, PendingApproval> {
  const out = new Map<string, PendingApproval>();
  const items =
    payload && typeof payload === 'object' ? (payload as { items?: unknown }).items : undefined;
  if (!Array.isArray(items)) return out;
  for (const raw of items as unknown[]) {
    if (!raw || typeof raw !== 'object') continue;
    const item = raw as Record<string, unknown>;
    const recordId = typeof item['record_id'] === 'string' ? item['record_id'] : '';
    const approvalId = typeof item['approval_id'] === 'string' ? item['approval_id'] : '';
    if (!recordId || !approvalId) continue;
    out.set(recordId, {
      approvalId,
      requestedByMe: item['requested_by_me'] === true,
      canDecide: item['can_decide'] === true,
    });
  }
  return out;
}

/** `record` with the approval request it waits for, if `approvals` names one. */
export function withPendingApproval(
  record: ErpRecord,
  approvals: ReadonlyMap<string, PendingApproval> | undefined,
): ErpRecord {
  const approval =
    approvals && typeof record.id === 'string' ? approvals.get(record.id) : undefined;
  return approval ? { ...record, [PENDING_APPROVAL_FIELD]: approval } : record;
}

/**
 * Where the viewer follows a waiting request: the request itself in Approvals
 * when they may read requests, the requests they sent when it is theirs,
 * else nowhere (the record only says it waits).
 */
export function pendingApprovalPath(
  approval: PendingApproval,
  canViewApprovals: boolean,
): string | null {
  if (canViewApprovals)
    return `${erpModulePath('operations', 'approvals')}?record=${encodeURIComponent(approval.approvalId)}`;
  return approval.requestedByMe ? `${erpModulePath('operations', 'inbox')}?box=mine` : null;
}
