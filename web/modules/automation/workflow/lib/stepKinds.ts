import { getAction } from './actions';
import {
  DELAY_UNITS,
  type BranchCase,
  type DelayUnit,
  type WorkflowNodeData,
  type WorkflowNodeKind,
  type WorkflowPort,
} from './types';

/** What each step kind is set to: trigger events, delays, run settings, and the exits it draws. */

// ── Triggers ────────────────────────────────────────────────────────────────

export const MANUAL_EVENT = 'manual';
export const WEBHOOK_EVENT = 'webhook.received';
export const CUSTOM_CRON_EVENT = 'cron.custom';
export const STATUS_CHANGE_EVENT = 'entity.status_changed';
export const RECORD_TYPE_EVENTS: ReadonlySet<string> = new Set([
  'entity.created',
  'entity.updated',
  STATUS_CHANGE_EVENT,
  'entity.archived',
  'entity.restored',
  'entity.voided',
  'entity.deleted',
]);
export const CRON_PRESETS: Readonly<Record<string, string>> = {
  'cron.hourly': '0 * * * *',
  'cron.daily': '0 0 * * *',
  'cron.weekly': '0 0 * * 0',
  'cron.monthly': '0 0 1 * *',
};
export const MANUAL_SCHEDULE = 'manual-execution';
export const SCHEDULED_TRIGGER = 'receive-scheduled-trigger';
export const TRIGGER_TYPES: ReadonlySet<string> = new Set([
  SCHEDULED_TRIGGER,
  'receive-erp-event',
  'http-webhook',
]);

export function isScheduleEvent(event: unknown): boolean {
  return (
    typeof event === 'string' && (event === CUSTOM_CRON_EVENT || Object.hasOwn(CRON_PRESETS, event))
  );
}

export const TRIGGER_EVENTS: readonly {
  readonly group: string;
  readonly value: string;
  readonly label: string;
}[] = [
  { group: 'Start', value: MANUAL_EVENT, label: 'Started by hand' },
  { group: 'Start', value: WEBHOOK_EVENT, label: 'Webhook received' },
  { group: 'Schedule', value: 'cron.hourly', label: 'Every hour' },
  { group: 'Schedule', value: 'cron.daily', label: 'Every day' },
  { group: 'Schedule', value: 'cron.weekly', label: 'Every week' },
  { group: 'Schedule', value: 'cron.monthly', label: 'Every month' },
  { group: 'Schedule', value: CUSTOM_CRON_EVENT, label: 'Custom schedule' },
  { group: 'Records', value: 'entity.created', label: 'Record created' },
  { group: 'Records', value: 'entity.updated', label: 'Record updated' },
  { group: 'Records', value: STATUS_CHANGE_EVENT, label: 'Record status changed' },
  { group: 'Records', value: 'entity.archived', label: 'Record archived' },
  { group: 'Records', value: 'entity.restored', label: 'Record restored' },
  { group: 'Records', value: 'entity.voided', label: 'Record voided' },
  { group: 'Records', value: 'entity.deleted', label: 'Record deleted' },
  { group: 'Sales', value: 'sale.created', label: 'Sale created' },
  { group: 'Sales', value: 'sales_order.confirmed', label: 'Sales order confirmed' },
  { group: 'Sales', value: 'return.completed', label: 'Return completed' },
  { group: 'Sales', value: 'rma.submitted', label: 'RMA submitted' },
  { group: 'Sales', value: 'rma.approved', label: 'RMA approved' },
  { group: 'Sales', value: 'rma.rejected', label: 'RMA rejected' },
  { group: 'POS', value: 'pos.session.opened', label: 'POS session opened' },
  { group: 'POS', value: 'pos.session.closed', label: 'POS session closed' },
  { group: 'POS', value: 'pos.session.variance_exceeded', label: 'POS variance exceeded' },
  { group: 'POS', value: 'pos.cash.adjusted', label: 'POS cash adjusted' },
  { group: 'Inventory', value: 'stock.low', label: 'Stock low' },
  { group: 'Purchasing', value: 'purchase_order.approved', label: 'Purchase order approved' },
  { group: 'Purchasing', value: 'purchase_order.received', label: 'Purchase order received' },
  { group: 'Purchasing', value: 'goods_receipt.posted', label: 'Goods receipt posted' },
  { group: 'Invoices', value: 'invoice.created', label: 'Invoice created' },
  { group: 'Invoices', value: 'invoice.paid', label: 'Invoice paid' },
  { group: 'Invoices', value: 'invoice.became_overdue', label: 'Invoice became overdue (once)' },
  { group: 'Invoices', value: 'invoice.overdue', label: 'Invoice overdue (every day until paid)' },
  { group: 'Payments', value: 'payment.received', label: 'Payment received' },
  { group: 'Payments', value: 'payment.failed', label: 'Payment failed' },
  { group: 'Budget', value: 'budget.warning', label: 'Budget warning' },
  { group: 'Budget', value: 'budget.exceeded', label: 'Budget exceeded' },
  { group: 'Customers', value: 'customer.created', label: 'Customer created' },
  { group: 'Customers', value: 'loyalty.tier_changed', label: 'Loyalty tier changed' },
  { group: 'Customers', value: 'gift_card.issued', label: 'Gift card issued' },
  { group: 'Customers', value: 'gift_card.redeemed', label: 'Gift card redeemed' },
  { group: 'Promotions', value: 'promotion.launched', label: 'Promotion launched' },
  { group: 'Promotions', value: 'promotion.paused', label: 'Promotion paused' },
  { group: 'Promotions', value: 'promotion.expired', label: 'Promotion expired' },
  { group: 'Promotions', value: 'promotion.cancelled', label: 'Promotion cancelled' },
  { group: 'Support', value: 'support_case.created', label: 'Support case created' },
  { group: 'Support', value: 'support_case.resolved', label: 'Support case resolved' },
  { group: 'Support', value: 'support_case.closed', label: 'Support case closed' },
  { group: 'Support', value: 'ticket.created', label: 'Ticket created' },
  { group: 'Support', value: 'ticket.resolved', label: 'Ticket resolved' },
  { group: 'Support', value: 'ticket.closed', label: 'Ticket closed' },
  { group: 'Support', value: 'ticket.sla_breached', label: 'Ticket reply or resolution late' },
  { group: 'Support', value: 'support_case.sla_breached', label: 'Support case resolution late' },
];

/** Events the ready templates start from that the designer lists with the module events. */
const MODULE_EVENT_LABELS: Readonly<Record<string, string>> = {
  'bill.issued': 'Supplier bill recorded',
  'customer.credit_limit_exceeded': 'Customer over the credit limit',
  'employee.hired': 'Employee hired',
  'employee.terminated': 'Employee left',
  'expense.submitted': 'Expense submitted',
  'fiscal_period.closed': 'Accounting period closed',
  'leave.approved': 'Leave approved',
  'leave.requested': 'Leave requested',
  'payroll_run.approved': 'Payroll run approved',
  'product.price_changed': 'Product price changed',
  'purchase_order.sent': 'Purchase order sent',
  'quotation.expired': 'Quotation expired',
  'quotation.sent': 'Quotation sent',
  'sale.discount.applied': 'Discount given on a sale',
  'sale.voided': 'Sale voided',
  'stock.adjusted': 'Stock adjusted',
  'stock_count.submitted': 'Stock count submitted',
  'stock_transfer.shipped': 'Stock transfer sent',
  'task.overdue': 'Task overdue',
  'user.created': 'User created',
  'vendor_quotation.received': 'Supplier quotation received',
};

/** An event in words, or the event's own name when nothing here describes it. */
export function triggerEventLabel(event: string): string {
  return (
    TRIGGER_EVENTS.find((e) => e.value === event)?.label ?? MODULE_EVENT_LABELS[event] ?? event
  );
}

/** The trigger column of a stored workflow (`manual`, `scheduled`, a webhook, or the ERP event) as a label. */
export function triggerColumnLabel(trigger: string): string {
  if (!trigger || trigger === MANUAL_EVENT) return 'Started by hand';
  if (trigger === 'scheduled') return 'On a schedule';
  if (trigger.includes('webhook')) return 'Webhook';
  return triggerEventLabel(trigger);
}
// ── Delay ───────────────────────────────────────────────────────────────────

const DELAY_UNIT_MS: Readonly<Record<DelayUnit, number>> = {
  ms: 1,
  s: 1000,
  m: 60_000,
  h: 3_600_000,
  d: 86_400_000,
};
/** Longest pause the executor accepts (RunPolicy.MaxDelay). */
export const MAX_DELAY_MS = 31_536_000_000;

export function parseDelayNumber(value: unknown): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value !== 'string' || !/^(\d+(\.\d*)?|\.\d+)$/.test(value.trim())) return null;
  return Number(value.trim());
}

/** The pause in whole milliseconds; null while the amount is not a positive number. */
export function delayMilliseconds(
  data: Pick<WorkflowNodeData, 'delayAmount' | 'delayUnit'>,
): number | null {
  const amount = parseDelayNumber(data.delayAmount ?? 1);
  if (amount === null) return null;
  const ms = Math.round(amount * DELAY_UNIT_MS[data.delayUnit ?? 's']);
  return ms > 0 ? ms : null;
}

/** A stored pause in the largest unit that shows it exactly. */
export function delayFromMilliseconds(ms: number): { delayAmount: number; delayUnit: DelayUnit } {
  const unit = [...DELAY_UNITS].reverse().find((u) => ms % DELAY_UNIT_MS[u] === 0) ?? 'ms';
  return { delayAmount: ms / DELAY_UNIT_MS[unit], delayUnit: unit };
}

// ── Run settings (node metadata the executor reads) ─────────────────────────

export const FAILABLE_KINDS: ReadonlySet<WorkflowNodeKind> = new Set(['action', 'script']);
export const MAX_RETRIES = 5;

export function runSettingsFromMetadata(
  metadata: Readonly<Record<string, string>> | undefined,
): Partial<WorkflowNodeData> {
  const retries = Number(metadata?.['retries']);
  return {
    ...(Number.isInteger(retries) && retries > 0 && retries <= MAX_RETRIES ? { retries } : {}),
    ...(metadata?.['onError'] === 'errorPath' ? { onError: 'errorPath' as const } : {}),
  };
}

export function metadataWithRunSettings(
  loaded: Readonly<Record<string, string>> | undefined,
  data: WorkflowNodeData,
): Record<string, string> | undefined {
  const next: Record<string, string> = { ...loaded };
  delete next['retries'];
  delete next['onError'];
  if (data.retries && data.retries > 0)
    next['retries'] = String(Math.min(Math.round(data.retries), MAX_RETRIES));
  if (data.onError === 'errorPath') next['onError'] = 'errorPath';
  return Object.keys(next).length > 0 ? next : undefined;
}

// ── Ports ───────────────────────────────────────────────────────────────────

const DEFAULT_CASE_PORT = 'default';
export const ERROR_PORT = 'onError';
export const DEFAULT_BRANCH_SELECTOR = '{{entity.status}}';

export function branchCaseLabel(branchCase: BranchCase, index: number): string {
  return branchCase.label.trim() || branchCase.match?.trim() || `Case ${index + 1}`;
}

/**
 * The exits a step draws. `plain` is the unnamed output; `ports` are named
 * ones. A condition, branch or approval routes only through named ports.
 */
export function exitsOf(
  kind: WorkflowNodeKind,
  data: WorkflowNodeData,
): { plain: boolean; ports: WorkflowPort[] } {
  const error: WorkflowPort[] =
    FAILABLE_KINDS.has(kind) && data.onError === 'errorPath'
      ? [{ id: ERROR_PORT, label: 'If it fails', tone: 'bad' }]
      : [];
  switch (kind) {
    case 'output':
    case 'note':
      return { plain: false, ports: [] };
    case 'condition':
      return {
        plain: false,
        ports: [
          { id: 'true', label: 'Yes', tone: 'good' },
          { id: 'false', label: 'No', tone: 'bad' },
        ],
      };
    case 'branch':
      return {
        plain: false,
        ports: [
          ...(data.cases ?? []).map((c, i): WorkflowPort => ({
            id: c.id,
            label: branchCaseLabel(c, i),
            tone: 'accent',
          })),
          { id: DEFAULT_CASE_PORT, label: 'Otherwise', tone: 'neutral' },
        ],
      };
    case 'action': {
      const ports = getAction(data.actionType)?.ports ?? [];
      if (ports.length === 0) return { plain: true, ports: error };
      return {
        plain: false,
        ports: [
          ...ports.map((p): WorkflowPort => ({
            id: p.id,
            label: p.label,
            tone: p.id === 'rejected' ? 'bad' : 'good',
          })),
          ...error,
        ],
      };
    }
    default:
      return { plain: true, ports: error };
  }
}
