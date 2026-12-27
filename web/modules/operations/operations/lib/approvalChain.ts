import { erpModulePath } from '@erp/erpPaths';
import { humanize, type ErpTone } from '@erp/kit/entity';

/**
 * Where an approval request stands in its chain, read from the request row
 * (`backend/erp/internal/platform/approvalchain`): `chain` is the snapshot of
 * the chain it was routed by (stages, SLA, escalation), `approvals` the
 * decisions so far (oldest first), `current_level` the 1-based stage it
 * waits at. A request without a chain has one stage: its `required_approvers`.
 */

export type StageState = 'done' | 'current' | 'waiting' | 'rejected' | 'cancelled';

export const STAGE_TONES: Readonly<Record<StageState, ErpTone>> = {
  done: 'good',
  current: 'accent',
  waiting: 'neutral',
  rejected: 'bad',
  cancelled: 'neutral',
};

export interface StageView {
  readonly number: number;
  readonly name: string;
  /** Who decides it, as people read it. */
  readonly approver: string;
  readonly required: number;
  readonly approvals: number;
  readonly state: StageState;
  readonly slaHours: number;
  /** For the current stage: when it is due (ISO), if it has a time limit. */
  readonly dueAt: string;
  readonly overdue: boolean;
  readonly escalated: boolean;
}

interface Decision {
  readonly decision: string;
  readonly userId: string;
  readonly role: string;
  readonly at: string;
  readonly reason: string;
  readonly stage: number;
  readonly selfApproved: boolean;
}

export interface ChainProgress {
  /** The chain, or what made one for this request: `workflow:<id>`, `rule:<key>`, `default:<kind>`. */
  readonly chainId: string;
  readonly chainName: string;
  readonly byChain: boolean;
  readonly stages: readonly StageView[];
  /** 0-based index of the stage waiting for a decision; -1 once closed. */
  readonly current: number;
  readonly decisions: readonly Decision[];
}

type Row = Readonly<Record<string, unknown>>;

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown) => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

function decode(value: unknown): unknown {
  if (typeof value !== 'string') return value;
  try {
    return JSON.parse(value) as unknown;
  } catch {
    return null;
  }
}

function record(value: unknown): Row {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as Row) : {};
}

/** "company_admin" → "Company admin", "user:<id>" → "A named person". */
export function approverLabel(approver: Row | string): string {
  if (typeof approver === 'string') {
    return approver.startsWith('user:') ? 'A named person' : humanize(approver);
  }
  if (text(approver['type']) === 'user') return 'A named person';
  return text(approver['name']) || humanize(text(approver['role'])) || 'Approver';
}

/** Who may decide a stage: a rule can name several people, and any of them may. */
function stageApprovers(stage: Row): string {
  const approver = stage['approver'];
  if (typeof approver === 'string') return approver;
  const others = Array.isArray(stage['others']) ? (stage['others'] as unknown[]) : [];
  return [approver, ...others].map((one) => approverLabel(record(one))).join(' or ');
}

function readDecisions(row: Row): Decision[] {
  const list = decode(row['approvals']);
  if (!Array.isArray(list)) return [];
  return list
    .map((raw) => record(raw))
    .map((d) => ({
      decision: text(d['decision']).toLowerCase(),
      userId: text(d['approver_user_id']),
      role: text(d['approver_role']),
      at: text(d['decided_at']),
      reason: text(d['reason']),
      stage: num(d['stage']) || 1,
      selfApproved: d['self_approved'] === true,
    }))
    .filter((d) => d.decision);
}

export function readChainProgress(row: Row, now: Date): ChainProgress {
  const status = text(row['status']).toLowerCase() || 'pending';
  const snap = record(decode(row['chain']));
  const rawStages = Array.isArray(snap['stages']) ? (snap['stages'] as unknown[]).map(record) : [];
  const decisions = readDecisions(row);
  const byChain = text(snap['id']) !== '' && rawStages.length > 0;
  const required = decode(row['required_approvers']);
  const stages: Row[] = byChain
    ? rawStages
    : [
        {
          name: 'Approval',
          approver: Array.isArray(required)
            ? (required as unknown[])
                .filter((t): t is string => typeof t === 'string')
                .map(approverLabel)
                .join(' or ') || 'An approver'
            : 'An approver',
          required_approvals: 1,
        },
      ];
  const level = Math.min(Math.max(num(row['current_level']) || 1, 1), stages.length);
  const lastRejected = [...decisions].reverse().find((d) => d.decision === 'rejected');
  const closedAt = status === 'rejected' ? (lastRejected?.stage ?? level) : level;
  const dueAt = text(snap['stage_due_at']);
  const due = dueAt ? new Date(dueAt).getTime() : Number.NaN;
  const escalated = text(snap['escalated_at']) !== '';

  const views = stages.map((stage, i): StageView => {
    const number = i + 1;
    let state: StageState;
    if (status === 'approved') state = 'done';
    else if (status === 'rejected')
      state = number < closedAt ? 'done' : number === closedAt ? 'rejected' : 'waiting';
    else if (status === 'cancelled')
      state = number < closedAt ? 'done' : number === closedAt ? 'cancelled' : 'waiting';
    else state = number < level ? 'done' : number === level ? 'current' : 'waiting';
    const isCurrent = state === 'current';
    return {
      number,
      name: text(stage['name']) || `Stage ${number}`,
      approver: stageApprovers(stage),
      required: Math.max(1, num(stage['required_approvals']) || 1),
      approvals: decisions.filter((d) => d.stage === number && d.decision === 'approved').length,
      state,
      slaHours: num(stage['sla_hours']),
      dueAt: isCurrent && byChain ? dueAt : '',
      overdue: isCurrent && byChain && !Number.isNaN(due) && due < now.getTime(),
      escalated: isCurrent && byChain && escalated,
    };
  });

  return {
    chainId: byChain ? text(snap['id']) : '',
    chainName: byChain ? text(snap['name']) || 'Approval chain' : '',
    byChain,
    stages: views,
    current: status === 'pending' ? level - 1 : -1,
    decisions,
  };
}

/** "Due in 3 h", "2 d overdue"; empty without a due time. */
export function dueText(stage: StageView, now: Date): string {
  if (!stage.dueAt) return '';
  const ms = new Date(stage.dueAt).getTime() - now.getTime();
  if (Number.isNaN(ms)) return '';
  const abs = Math.abs(ms);
  const span =
    abs >= 86_400_000
      ? `${Math.round(abs / 86_400_000)} d`
      : abs >= 3_600_000
        ? `${Math.round(abs / 3_600_000)} h`
        : `${Math.max(1, Math.round(abs / 60_000))} min`;
  return ms < 0 ? `${span} overdue` : `Due in ${span}`;
}

/** The screen that shows the record a request is about, when the ERP has one. */
const RECORD_SCREENS: Readonly<Record<string, readonly [module: string, surface: string]>> = {
  expense: ['finance', 'expenses'],
  leave_request: ['hr', 'leave-requests'],
  payroll_run: ['payroll', 'runs'],
  stock_count: ['inventory', 'counts'],
  stock_adjustment: ['inventory', 'adjustments'],
  timesheet: ['timesheets', 'timesheets'],
  purchase_order: ['purchasing', 'orders'],
  sales_order: ['sales', 'orders'],
  journal_entry: ['finance', 'journals'],
  budget: ['budgeting', 'budgets'],
  customer_credit_limit: ['customers', 'directory'],
  supplier_bill: ['finance', 'bills'],
  supplier_payment: ['finance', 'payments'],
  customer_refund: ['finance', 'payments'],
};

export function recordPath(entityType: string, entityId: string): string | null {
  const screen = RECORD_SCREENS[entityType.trim().toLowerCase()];
  if (!screen || !entityId) return null;
  return `${erpModulePath(screen[0], screen[1])}?record=${encodeURIComponent(entityId)}`;
}

const REQUEST_LABELS: Readonly<Record<string, string>> = {
  posapproval: 'Till approval',
  workflow_run: 'Workflow step',
};

export function requestLabel(entityType: string): string {
  const key = entityType.trim();
  return REQUEST_LABELS[key.toLowerCase()] ?? humanize(key || 'request');
}
