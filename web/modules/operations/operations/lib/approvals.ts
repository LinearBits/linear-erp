import { COMPANY_ADMIN_ROLES, viewerHasRole, type ErpActionContext } from '@erp/kit/actionRules';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import type { EntityRows } from '@erp/kit/rows';
import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const APPROVAL_TYPE_INVALIDATIONS: Readonly<Record<string, readonly string[]>> = {
  leave_request: ['entity:LeaveRequest:', 'entity:LeaveBalance:', 'hr:leave-review:'],
  expense: ['entity:Expense:'],
  timesheet: ['entity:Timesheet:'],
  stock_count: ['entity:StockCount:'],
  stock_adjustment: ['entity:StockAdjustment:'],
  payroll_run: ['entity:PayrollRun:'],
  purchase_order: ['entity:PurchaseOrder:'],
  sales_order: ['entity:SalesOrder:'],
  customer_credit_limit: ['entity:Customer:'],
  journal_entry: ['entity:JournalEntry:'],
  budget: ['entity:Budget:'],
  supplier_bill: ['entity:SupplierBill:'],
  supplier_payment: ['entity:SupplierPayment:'],
  customer_refund: ['entity:Return:'],
};

/** Cache prefixes invalidated when an approval request for `entityType` is decided. */
export function invalidationPrefixesForApprovalType(entityType: string): readonly string[] {
  return [
    'operations:inbox',
    'operations:hub',
    'entity:ApprovalWorkflow:',
    ...(APPROVAL_TYPE_INVALIDATIONS[entityType] ?? []),
  ];
}

const decide =
  (decision: 'approved' | 'rejected' | 'cancelled') =>
  async (record: ErpRecord, input: ErpActionInput) => {
    const result = await callErpFunction('decideApprovalRequest', {
      approval_id: record.id,
      decision,
      ...(input.reason ? { reason: input.reason } : {}),
    });
    for (const prefix of invalidationPrefixesForApprovalType(text(record['entity_type']))) {
      invalidateErpResources(prefix);
    }
    return result;
  };

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function objectOf(value: unknown): Record<string, unknown> {
  if (typeof value === 'string' && value.trim().startsWith('{')) {
    try {
      return objectOf(JSON.parse(value));
    } catch {
      return {};
    }
  }
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function listOf(value: unknown): readonly unknown[] {
  if (typeof value === 'string' && value.trim().startsWith('[')) {
    try {
      return listOf(JSON.parse(value));
    } catch {
      return [];
    }
  }
  return Array.isArray(value) ? value : [];
}

/** Whether the request was routed by an approval chain (its `chain` snapshot). */
function isChainRequest(record: ErpRecord): boolean {
  return text(objectOf(record['chain'])['id']) !== '';
}

/** Who submitted the request or entered its record: they may not decide it. */
function requesterIds(record: ErpRecord): readonly string[] {
  return [
    ...listOf(objectOf(record['chain'])['requester_ids']),
    ...listOf(objectOf(record['raw_payload'])['requester_ids']),
  ]
    .map(text)
    .filter(Boolean);
}

/** The absent approver the viewer would decide the request for, or ''. */
export const decidesFor = (record: ErpRecord): string => text(record['decides_for']);

/**
 * Whether the viewer may approve or reject the request: not one they sent
 * (unless the server marks it `can_self_approve`, nobody else being able to),
 * and not a chain stage they already approved.
 */
export function mayDecideApproval(record: ErpRecord, ctx: ErpActionContext): boolean {
  const userId = text(ctx.userId);
  if (!userId) return true;
  if (requesterIds(record).includes(userId) && record['can_self_approve'] !== true) return false;
  const stage = Number(record['current_level']);
  return !(
    isChainRequest(record) &&
    listOf(record['approvals']).some((entry) => {
      const decision = objectOf(entry);
      return (
        [decision['approver_user_id'], decision['on_behalf_of']].map(text).includes(userId) &&
        Number(decision['stage']) === stage
      );
    })
  );
}

/** Whether the viewer may withdraw the request: a company admin, or (outside a chain) whoever sent it. */
export function mayWithdrawApproval(record: ErpRecord, ctx: ErpActionContext): boolean {
  const userId = text(ctx.userId);
  if (!userId || viewerHasRole(ctx, COMPANY_ADMIN_ROLES)) return true;
  if (isChainRequest(record)) return false;
  return (
    requesterIds(record).includes(userId) ||
    text(record['created_by_id']) === userId ||
    text(record['created_by']) === userId
  );
}

// The server decides can_self_approve on a routed request from its required_approvers.
const DECIDE_FIELDS = [
  'chain',
  'raw_payload',
  'approvals',
  'current_level',
  'required_approvers',
  'can_self_approve',
  'decides_for',
];

/**
 * The approvals inbox (linear-erp `operations/ApprovalsContent`). A verdict is
 * `decideApprovalRequest`; a chain moves to its next stage when its current
 * one decides, and the record moves when the last stage does.
 */
/**
 * The decisions a request has had, one row each: the stage, what was decided,
 * by whom and when. Older seeded requests say approved_by and approved_at.
 */
const DECISION_ROWS: EntityRows = {
  noun: 'decision',
  empty: 'No decisions yet',
  toRow: (item) => {
    const d = (item && typeof item === 'object' ? item : {}) as Record<string, unknown>;
    return {
      stage: d['level'] ?? d['stage'] ?? null,
      decision: text(d['decision']) || (d['approved_at'] ? 'approved' : ''),
      by: text(d['approver_user_id']) || text(d['approved_by']),
      for: text(d['on_behalf_of']),
      at: text(d['decided_at']) || text(d['approved_at']),
      reason: text(d['reason']) || text(d['comment']),
    };
  },
  fields: [
    { key: 'stage', label: 'Stage', type: 'integer' },
    {
      key: 'decision',
      label: 'Decision',
      type: 'enum',
      options: [
        { value: 'approved', label: 'Approved', tone: 'good' },
        { value: 'rejected', label: 'Rejected', tone: 'bad' },
        { value: 'cancelled', label: 'Withdrawn', tone: 'neutral' },
      ],
    },
    { key: 'by', label: 'By', type: 'ref', refEntity: 'User' },
    { key: 'for', label: 'Standing in for', type: 'ref', refEntity: 'User' },
    { key: 'at', label: 'When', type: 'datetime' },
    { key: 'reason', label: 'Reason', type: 'text' },
  ],
};

/**
 * Where the record each kind of request is about opens: its own page (`?id=`
 * or a path), else its list with the record open (`?record=`).
 */
const RECORD_PAGES: Readonly<Record<string, (id: string) => string>> = {
  expense: (id) => `${erpModulePath('finance', 'expenses')}?record=${id}`,
  leave_request: (id) => `${erpModulePath('hr', 'leave-requests')}?record=${id}`,
  payroll_run: (id) => `${erpModulePath('payroll', 'run-detail')}?id=${id}`,
  stock_count: (id) => erpModulePath('inventory', `counts/${id}`),
  stock_adjustment: (id) => `${erpModulePath('inventory', 'adjustments')}?record=${id}`,
  timesheet: (id) => `${erpModulePath('timesheets', 'timesheets')}?record=${id}`,
  customer_credit_limit: (id) => `${erpModulePath('customers', 'profile')}?id=${id}`,
  purchase_order: (id) => `${erpModulePath('purchasing', 'order')}?id=${id}`,
  sales_order: (id) => `${erpModulePath('sales', 'order')}?id=${id}`,
  journal_entry: (id) => `${erpModulePath('finance', 'journals')}?record=${id}`,
  budget: (id) => `${erpModulePath('budgeting', 'budgets')}?record=${id}`,
  supplier_bill: (id) => `${erpModulePath('finance', 'bills')}?record=${id}`,
  supplier_payment: (id) => `${erpModulePath('finance', 'payments')}?record=${id}`,
  customer_refund: (id) => `${erpModulePath('finance', 'payments')}?record=${id}`,
};

const REQUEST_LABELS: Readonly<Record<string, string>> = {
  expense: 'expense',
  leave_request: 'leave request',
  payroll_run: 'payroll run',
  stock_count: 'stock count',
  stock_adjustment: 'stock adjustment',
  timesheet: 'timesheet',
  customer_credit_limit: 'customer',
  purchase_order: 'purchase order',
  sales_order: 'sales order',
  journal_entry: 'journal entry',
  budget: 'budget',
  supplier_bill: 'supplier bill',
  supplier_payment: 'supplier payment',
  customer_refund: 'customer refund',
};

/** The record a request is about, as a link to where it opens; null for kinds with no page. */
export function approvalRecordLink(record: ErpRecord): { to: string; label: string } | null {
  const type = text(record['entity_type']);
  const id = text(record['entity_id']);
  const page = RECORD_PAGES[type];
  if (!id || !page) return null;
  return {
    to: page(encodeURIComponent(id)),
    label: `Open the ${REQUEST_LABELS[type] ?? 'record'}`,
  };
}

export const approvalsSurface = defineEntitySurface({
  id: 'approvals',
  entity: 'ApprovalWorkflow',
  title: 'Approvals',
  noun: 'Approval request',
  description:
    'Requests that need a decision: leave, stock adjustments, payroll runs, till overrides.',
  resource: 'approvalworkflow',
  titleField: 'entity_type',
  defaultSort: '-created_at',
  searchFields: ['entity_type'],
  statusTabs: ['pending', 'approved', 'rejected', 'cancelled'],
  fields: [
    {
      key: 'entity_type',
      label: 'Request',
      type: 'enum',
      column: true,
      options: [
        { value: 'expense', label: 'Expense' },
        { value: 'leave_request', label: 'Leave request' },
        { value: 'payroll_run', label: 'Payroll run' },
        { value: 'stock_count', label: 'Stock count' },
        { value: 'stock_adjustment', label: 'Stock adjustment' },
        { value: 'timesheet', label: 'Timesheet' },
        { value: 'customer_credit_limit', label: 'Customer credit limit' },
        { value: 'purchase_order', label: 'Purchase order' },
        { value: 'sales_order', label: 'Sales order' },
        { value: 'journal_entry', label: 'Journal entry' },
        { value: 'budget', label: 'Budget' },
        { value: 'supplier_bill', label: 'Supplier bill' },
        { value: 'supplier_payment', label: 'Supplier payment' },
        { value: 'customer_refund', label: 'Customer refund' },
        { value: 'workflow_run', label: 'Workflow step' },
        { value: 'POSApproval', label: 'Till approval' },
      ],
    },
    withFieldLink(
      { key: 'entity_id', label: 'Record', type: 'text', column: false },
      approvalRecordLink,
    ),
    { key: 'current_level', label: 'Stage', type: 'integer', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'pending', label: 'Waiting', tone: 'warn' },
        { value: 'approved', label: 'Approved', tone: 'good' },
        { value: 'rejected', label: 'Rejected', tone: 'bad' },
        { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
      ],
    },
    { key: 'created_at', label: 'Requested', type: 'datetime', column: true },
    { key: 'updated_at', label: 'Last change', type: 'datetime', column: false },
    {
      key: 'approvals',
      label: 'Decisions so far',
      type: 'json',
      column: false,
      rows: DECISION_ROWS,
    },
  ],
  actions: [
    {
      id: 'approve',
      label: 'Approve',
      from: ['pending'],
      permission: 'approvalworkflow:approve',
      run: decide('approved'),
      done: 'Approved',
      when: mayDecideApproval,
      whenFields: DECIDE_FIELDS,
      unavailableReason: "You can't decide a request you sent, or a stage you already approved",
    },
    {
      id: 'reject',
      label: 'Reject',
      from: ['pending'],
      permission: 'approvalworkflow:approve',
      danger: true,
      reason: { label: 'Why is it rejected?', required: true },
      run: decide('rejected'),
      done: 'Rejected',
      when: mayDecideApproval,
      whenFields: DECIDE_FIELDS,
      unavailableReason: "You can't decide a request you sent, or a stage you already approved",
    },
    {
      id: 'withdraw',
      label: 'Withdraw',
      from: ['pending'],
      permission: 'approvalworkflow:approve',
      confirm:
        'The request closes without a decision and its record is sent back, as a rejection would: a payment or refund waiting for it is cancelled. Only whoever sent it or a company admin can withdraw it.',
      run: decide('cancelled'),
      done: 'Request withdrawn',
      when: mayWithdrawApproval,
      whenFields: ['chain', 'raw_payload', 'created_by_id', 'created_by'],
      unavailableReason: 'Only whoever sent a request or a company admin can withdraw it',
    },
  ],
});
