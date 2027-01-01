import type { ErpRecord } from '@erp/kit/entity';
import { ErpApiError } from '@erp-platform/api/http';
import { ruleBehind, type RefusingRule } from '@erp-platform/api/ruleRefusal';

/**
 * Manager approval at the till. Checkout and returns refuse a step over the
 * cashier's limit with `details.reason = approval_required` and the binding
 * an approval must carry (action, resource, amount). A manager approves that
 * exact binding — with their PIN at the till, or from another device through
 * a remote request — and the till retries the step with the
 * server-minted token in the field that step reads. Nothing here decides
 * money: the server re-checks the approver's own limit when it spends it.
 */

type ApprovalAction =
  | 'apply_discount'
  | 'void_sale'
  | 'process_return'
  | 'cash_refund'
  | 'refund_deposit'
  | 'open_session'
  | 'close_session_with_variance'
  | 'force_close_session'
  | 'cash_out'
  | 'tax_exempt_override'
  | 'return_window_override'
  | 'discard_offline_sale'
  | 'resolve_offline_return';

/** The request field each step reads its approval token from. */
const TOKEN_FIELD: Readonly<Record<ApprovalAction, string>> = {
  apply_discount: 'discount_approval_token',
  void_sale: 'approval_token',
  process_return: 'approval_token',
  cash_refund: 'cash_refund_approval_token',
  refund_deposit: 'approval_token',
  open_session: 'approval_token',
  close_session_with_variance: 'approval_token',
  force_close_session: 'approval_token',
  cash_out: 'approval_token',
  tax_exempt_override: 'tax_exempt_approval_token',
  return_window_override: 'window_override_token',
  discard_offline_sale: 'approval_token',
  resolve_offline_return: 'approval_token',
};

const TITLES: Readonly<Record<ApprovalAction, string>> = {
  apply_discount: 'A discount needs a manager',
  void_sale: 'Void a sale',
  process_return: 'A refund needs a manager',
  cash_refund: 'Cash back on a card sale',
  refund_deposit: 'Money paid ahead goes back',
  open_session: 'Approve opening cash',
  close_session_with_variance: 'Approve drawer difference',
  force_close_session: 'Force-close a till',
  cash_out: 'Approve cash paid out',
  tax_exempt_override: 'Approve tax-exempt override',
  return_window_override: 'Return after the return window',
  discard_offline_sale: 'Discard an offline sale',
  resolve_offline_return: 'Settle an offline return',
};

export interface ApprovalNeed {
  readonly action: ApprovalAction;
  /** What the approval is bound to: the till session (discounts) or the sale (refunds). */
  readonly resourceId: string;
  /** The bound amount; the server compares it to a minor unit. */
  readonly amount: number | null;
  /** How deep a discount cuts, so an approver whose own limit is lower hears it at once. */
  readonly discountPct: number | null;
  /** The server's own words for why. */
  readonly message: string;
  /** The rule of the company that asks for it, when it is not a limit of the role. */
  readonly rule: RefusingRule | null;
  /** A token was offered and refused (expired, the approver's limit too low): ask again. */
  readonly refused: boolean;
  readonly tokenField: string;
  readonly title: string;
}

/** The approval to settle a sale or refund the server refused once it was sent. */
export function offlineEntryNeed(entry: {
  readonly kind: 'sale' | 'return';
  readonly idempotencyKey: string;
  readonly amount: number;
}): ApprovalNeed {
  const action = entry.kind === 'sale' ? 'discard_offline_sale' : 'resolve_offline_return';
  return {
    action,
    resourceId: entry.idempotencyKey,
    amount: entry.amount,
    discountPct: null,
    message:
      entry.kind === 'sale'
        ? 'Another person who may void sales has to approve this.'
        : 'Another person who may give refunds has to approve this.',
    rule: null,
    refused: false,
    tokenField: TOKEN_FIELD[action],
    title: TITLES[action],
  };
}

function isAction(value: unknown): value is ApprovalAction {
  return typeof value === 'string' && Object.hasOwn(TOKEN_FIELD, value);
}

function finite(value: unknown): number | null {
  const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(n) ? n : null;
}

const NEEDS_APPROVAL = new Set([
  'approval_required',
  'approval_refused',
  'approver_limit_exceeded',
  'manager_approval_required',
  'variance_approval_required',
  'cash_out_approval_required',
  'return_window_expired',
]);

/**
 * The approval a refused step asks for, or null when the refusal is about
 * something else. A refund names no resource (it is the sale being returned),
 * so `saleId` fills it in.
 */
export function approvalNeedFrom(
  err: unknown,
  context: { readonly saleId?: string | undefined } = {},
): ApprovalNeed | null {
  if (!(err instanceof ErpApiError) || ![403, 422].includes(err.status)) return null;
  return err.details && typeof err.details === 'object'
    ? needFromDetails(err.details as Record<string, unknown>, err.message, err.status, context)
    : null;
}

function needFromDetails(
  details: Record<string, unknown>,
  message: string,
  status: number,
  context: { readonly saleId?: string | undefined } = {},
): ApprovalNeed | null {
  const reason = String(details['reason'] ?? '');
  const action = details['approval_action'];
  if (!NEEDS_APPROVAL.has(reason) || !isAction(action)) return null;
  const tillControl =
    action === 'open_session' ||
    action === 'close_session_with_variance' ||
    action === 'force_close_session' ||
    action === 'cash_out';
  // A return past its window is refused as a validation error (422), not a 403.
  const windowOverride = action === 'return_window_override';
  if (!tillControl && !windowOverride && status !== 403) return null;
  const resourceId =
    typeof details['resource_id'] === 'string' && details['resource_id']
      ? details['resource_id']
      : action === 'process_return' || windowOverride
        ? (context.saleId ?? '')
        : '';
  if (!resourceId) return null;
  const amount = finite(details['amount']) ?? finite(details['net_refund']);
  if (tillControl && (amount === null || amount < 0)) return null;
  return {
    action,
    resourceId,
    amount,
    discountPct: finite(details['discount_pct']),
    message,
    rule: ruleBehind(details),
    refused: reason === 'approval_refused' || reason === 'approver_limit_exceeded',
    tokenField: TOKEN_FIELD[action],
    title: TITLES[action],
  };
}

/**
 * The approval `checkSaleApproval` says this cart needs before payment is
 * taken, or null when the cashier may book it alone.
 */
export function saleApprovalNeed(res: unknown): ApprovalNeed | null {
  if (!res || typeof res !== 'object') return null;
  const { required, approval, message } = res as Record<string, unknown>;
  if (required !== true || !approval || typeof approval !== 'object') return null;
  return needFromDetails(approval as Record<string, unknown>, String(message ?? ''), 403);
}

/** Why the shop has not the stock for this cart, as `checkSaleApproval` says it, or null. */
export function saleBlocked(res: unknown): string | null {
  if (!res || typeof res !== 'object') return null;
  const { blocked, message } = res as Record<string, unknown>;
  return blocked === true && typeof message === 'string' && message ? message : null;
}

/**
 * What the cashier sends with the request: their reason and what it is about
 * ("Price match · 50% off goods worth EGP 250.00"). Only the bound amount is
 * the server's figure; the manager reads this as the cashier's own words.
 */
export function askNote(
  need: ApprovalNeed,
  reason: string | undefined,
  goods: number,
  money: (n: number) => string,
): string {
  const share =
    need.action === 'apply_discount' && need.amount !== null && goods > 0
      ? `${Number(((need.amount / goods) * 100).toFixed(1))}% off goods worth ${money(goods)}`
      : '';
  return [reason?.trim(), share].filter(Boolean).join(' · ');
}

/** The approval target every way of approving sends (`approval_action`, `_resource_id`, `_amount`). */
export function approvalTarget(need: ApprovalNeed): Record<string, unknown> {
  return {
    approval_action: need.action,
    approval_resource_id: need.resourceId,
    ...(need.amount !== null ? { approval_amount: need.amount } : {}),
    ...(need.discountPct !== null ? { approval_discount_pct: need.discountPct } : {}),
  };
}

/** Why an approval did not happen, as a sentence for the till. */
export function approvalRefusal(err: unknown, fallback: string): string {
  const said = err instanceof Error ? err.message.trim() : '';
  if (/^invalid pin\b/i.test(said)) return 'That PIN is not right. Check it and try again.';
  return said ? said.charAt(0).toUpperCase() + said.slice(1) : fallback;
}

/** A PIN or sign-in check answers `{ success, data: { approval_token } }`; some paths unwrap `data`. */
export function tokenFrom(res: unknown): string | null {
  if (!res || typeof res !== 'object') return null;
  const top = res as Record<string, unknown>;
  const data =
    top['data'] && typeof top['data'] === 'object' ? (top['data'] as Record<string, unknown>) : top;
  const token = data['approval_token'] ?? top['approval_token'];
  return typeof token === 'string' && token.trim() ? token.trim() : null;
}

type RemoteStatus = 'pending' | 'approved' | 'rejected' | 'cancelled' | 'expired';

export interface RemoteOutcome {
  readonly status: RemoteStatus;
  readonly token: string | null;
  readonly decidedBy: string;
  /** What the manager wrote with the decision, for the cashier. */
  readonly reason: string;
}

const REMOTE_STATUSES: readonly RemoteStatus[] = [
  'pending',
  'approved',
  'rejected',
  'cancelled',
  'expired',
];

/** What `claimPosRemoteApproval` reported; an unknown status reads as still pending. */
export function remoteOutcome(res: unknown): RemoteOutcome {
  const row = res && typeof res === 'object' ? (res as Record<string, unknown>) : {};
  const raw = String(row['status'] ?? '').toLowerCase();
  const status = REMOTE_STATUSES.find((s) => s === raw) ?? 'pending';
  const token = typeof row['approval_token'] === 'string' ? row['approval_token'].trim() : '';
  return {
    status,
    token: token || null,
    decidedBy: String(row['approved_by_name'] ?? '').trim(),
    reason: String(row['decision_reason'] ?? '').trim(),
  };
}

/** How long a remote request waits for an answer (the server's TTL). */
export const REMOTE_TTL_MS = 10 * 60_000;

/** Quick at first (a manager standing nearby), then easing off to every 4 s. */
export function pollDelayMs(attempt: number): number {
  return Math.min(4000, 1500 + Math.max(0, attempt) * 500);
}

/** `m:ss` left of a request sent at `sentAt`; `0:00` once it has run out. */
export function timeLeft(sentAt: number, now: number, ttl = REMOTE_TTL_MS): string {
  const left = Math.max(0, Math.ceil((sentAt + ttl - now) / 1000));
  return `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`;
}

/** One request waiting on the manager's screen. */
export interface TillRequest {
  readonly id: string;
  readonly action: string;
  readonly title: string;
  readonly resourceId: string;
  /** The bound amount (sent back verbatim when deciding), or null when none is bound. */
  readonly boundAmount: number | null;
  /** What is at stake for display: the bound amount, or the sale total for a void. */
  readonly shownAmount: number | null;
  readonly discountPct: number | null;
  readonly requesterId: string;
  readonly cashier: string;
  readonly register: string;
  readonly reason: string;
  /** The rule of the company the cashier was sent here by, or ''. */
  readonly rule: string;
  readonly submittedAt: number | null;
  readonly stale: boolean;
}

const OTHER_TITLES: Readonly<Record<string, string>> = {
  void_sale: 'Void a sale',
  open_session: 'Open a till',
  close_session_with_variance: 'Close a till with a difference',
  force_close_session: 'Force-close a till',
  reset_gift_card_pin: 'Reset a gift card PIN',
  petty_cash: 'Petty cash',
  cash_out: 'Cash out of the drawer',
};

function actionTitle(action: string): string {
  return isAction(action)
    ? TITLES[action]
    : (OTHER_TITLES[action] ?? action.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase()));
}

function obj(value: unknown): Record<string, unknown> {
  if (typeof value === 'string') {
    try {
      const parsed: unknown = JSON.parse(value);
      return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {};
    } catch {
      return {};
    }
  }
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
}

/** A pending POS approval row (`ApprovalWorkflow`, entity type `POSApproval`) for display. */
export function tillRequestFrom(row: ErpRecord, now: number): TillRequest | null {
  const id = typeof row.id === 'string' ? row.id : '';
  const payload = obj(row['raw_payload']);
  const binding = obj(payload['binding']);
  const meta = obj(payload['metadata']);
  const action = String(binding['action'] ?? meta['action'] ?? '');
  const resourceId = String(binding['resource_id'] ?? '');
  if (!id || !action || !resourceId) return null;
  const boundAmount = 'amount' in binding ? finite(binding['amount']) : null;
  const requestedAt = Date.parse(String(meta['submitted_at'] ?? ''));
  const submitted = Number.isNaN(requestedAt)
    ? Date.parse(String(row['created_at'] ?? ''))
    : requestedAt;
  const submittedAt = Number.isNaN(submitted) ? null : submitted;
  return {
    id,
    action,
    title: actionTitle(action),
    resourceId,
    boundAmount,
    shownAmount: boundAmount ?? finite(meta['amount']),
    discountPct: action === 'apply_discount' ? finite(meta['discount_pct']) : null,
    requesterId: String(meta['requested_by'] ?? meta['cashier_id'] ?? '').trim(),
    cashier: String(meta['cashier_name'] ?? '').trim(),
    register: String(meta['register_name'] ?? '').trim(),
    reason: String(meta['reason'] ?? '').trim(),
    rule: String(meta['rule_title'] ?? '').trim(),
    submittedAt,
    stale: submittedAt === null || now - submittedAt >= REMOTE_TTL_MS,
  };
}

/** The `decidePosRemoteApproval` request: what the manager was shown must still match. */
export function decisionPayload(
  request: TillRequest,
  decision: 'approve' | 'reject',
  approverName: string,
  reason: string,
): Record<string, unknown> {
  return {
    id: request.id,
    decision,
    approval_action: request.action,
    approval_resource_id: request.resourceId,
    approval_amount: request.boundAmount,
    approver_name: approverName.trim(),
    ...(reason.trim() ? { reason: reason.trim() } : {}),
  };
}
