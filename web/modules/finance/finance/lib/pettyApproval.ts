import { ErpApiError } from '@erp-platform/api/http';

/**
 * Manager approval for a petty cash payout. The server refuses a payout by
 * someone who may not approve expenses with `details.reason =
 * approval_required` and what an approval must be bound to: the till session
 * and the amount. A manager approves exactly that, with their PIN here or
 * from another device, and the payout is sent again with the token. The
 * server checks the approver again when it spends the token.
 */
export interface PettyApprovalNeed {
  readonly sessionId: string;
  readonly amount: number;
  /** The server's own words for why. */
  readonly message: string;
  /** A token was offered and refused (run out, or its approver may not approve expenses). */
  readonly refused: boolean;
}

const REASONS = new Set(['approval_required', 'approval_refused']);

/** The approval a refused payout asks for, or null when the refusal is about something else. */
export function pettyApprovalNeed(err: unknown): PettyApprovalNeed | null {
  if (!(err instanceof ErpApiError) || err.status !== 403) return null;
  const details =
    err.details && typeof err.details === 'object'
      ? (err.details as Record<string, unknown>)
      : null;
  if (!details) return null;
  const reason = String(details['reason'] ?? '');
  if (!REASONS.has(reason) || details['approval_action'] !== 'petty_cash') return null;
  const sessionId = typeof details['resource_id'] === 'string' ? details['resource_id'].trim() : '';
  const amount = Number(details['amount']);
  if (!sessionId || !Number.isFinite(amount) || amount <= 0) return null;
  return { sessionId, amount, message: err.message, refused: reason === 'approval_refused' };
}

/** The target every way of approving sends: the payout's session and amount. */
export function pettyApprovalTarget(need: PettyApprovalNeed): Record<string, unknown> {
  return {
    approval_action: 'petty_cash',
    approval_resource_id: need.sessionId,
    approval_amount: need.amount,
  };
}

/** A PIN check answers `{ success, data: { approval_token } }`; some paths unwrap `data`. */
export function approvalTokenFrom(res: unknown): string | null {
  if (!res || typeof res !== 'object') return null;
  const top = res as Record<string, unknown>;
  const data =
    top['data'] && typeof top['data'] === 'object' ? (top['data'] as Record<string, unknown>) : top;
  const token = data['approval_token'] ?? top['approval_token'];
  return typeof token === 'string' && token.trim() ? token.trim() : null;
}

type RemoteStatus = 'pending' | 'approved' | 'rejected' | 'cancelled' | 'expired';

const REMOTE_STATUSES: readonly RemoteStatus[] = [
  'pending',
  'approved',
  'rejected',
  'cancelled',
  'expired',
];

export interface RemoteOutcome {
  readonly status: RemoteStatus;
  readonly token: string | null;
  readonly decidedBy: string;
}

/** What `claimPosRemoteApproval` reported; an unknown status reads as still pending. */
export function remoteOutcome(res: unknown): RemoteOutcome {
  const row = res && typeof res === 'object' ? (res as Record<string, unknown>) : {};
  const raw = String(row['status'] ?? '').toLowerCase();
  const status = REMOTE_STATUSES.find((s) => s === raw) ?? 'pending';
  const token = typeof row['approval_token'] === 'string' ? row['approval_token'].trim() : '';
  return { status, token: token || null, decidedBy: String(row['approved_by_name'] ?? '').trim() };
}

/**
 * A failed claim no later poll can get past (already collected, not this
 * user's, gone), unlike a lost connection, a timeout, or a rate limit.
 */
export function claimIsFinal(err: unknown): boolean {
  if (!(err instanceof ErpApiError)) return false;
  return err.status >= 400 && err.status < 500 && err.status !== 408 && err.status !== 429;
}

/** Quick at first (a manager standing nearby), then easing off to every 4 s. */
export function pollDelayMs(attempt: number): number {
  return Math.min(4000, 1500 + Math.max(0, attempt) * 500);
}
