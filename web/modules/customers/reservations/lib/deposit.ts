import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';

/** Where a reservation's deposit stands. None is asked for when it is empty. */
export const DEPOSIT_STATUS: readonly ErpFieldOption[] = [
  { value: 'due', label: 'To be paid', tone: 'warn' },
  { value: 'held', label: 'Held', tone: 'good' },
  { value: 'returned', label: 'Returned', tone: 'neutral' },
  { value: 'kept', label: 'Kept', tone: 'neutral' },
  { value: 'used', label: 'Now store credit', tone: 'good' },
  { value: 'waived', label: 'Not asked', tone: 'neutral' },
];

/** What `getReservationDeposit` answers. */
export interface Deposit {
  readonly status?: string;
  readonly amount: number;
  readonly currency: string;
  readonly paid_with?: string;
  /** What the company's terms say about a held deposit of a guest who is not coming. */
  readonly outcome?: 'return' | 'keep';
  readonly outcome_reason?: string;
  readonly note?: string;
}

export type DepositAction = 'take' | 'waive' | 'return' | 'keep' | 'undo';

export type PaidBy = 'cash' | 'card' | 'bank';

export const PAID_BY: readonly { value: PaidBy; label: string }[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'card', label: 'Card' },
  { value: 'bank', label: 'Bank transfer' },
];

export function depositStatus(record: ErpRecord | null | undefined): string {
  return String(record?.['deposit_status'] ?? '').toLowerCase();
}

export function useDeposit(reservationId: string) {
  return useErpResource(reservationId ? `reservations:deposit:${reservationId}` : null, (signal) =>
    callErpFunction<Deposit>('getReservationDeposit', { id: reservationId }, signal),
  );
}

/** Everything a deposit step changes. */
export function invalidateAfterDeposit() {
  for (const prefix of ['reservations:', 'entity:Reservation:', 'entity:Payment:']) {
    invalidateErpResources(prefix);
  }
}

const PAID_WITH: Readonly<Record<string, string>> = {
  cash: 'in cash',
  card: 'by card',
  bank: 'by bank transfer',
};

/** What the deposit is, in one sentence. */
export function depositText(deposit: Deposit): string {
  const amount = formatMoney(deposit.amount, deposit.currency);
  const how = deposit.paid_with
    ? ` ${PAID_WITH[deposit.paid_with] ?? `by ${deposit.paid_with}`}`
    : '';
  switch (deposit.status) {
    case 'due':
      return `${amount} is to be paid before this reservation is confirmed.`;
    case 'held':
      return `${amount} was paid${how} and is held until the visit.`;
    case 'returned':
      return `${amount} went back to the guest${how}.`;
    case 'kept':
      return `${amount} was kept and counts as income. No tax is worked out on it.`;
    case 'used':
      return `${amount} is the guest’s store credit. Take it as store credit when they pay the bill.`;
    case 'waived':
      return `The deposit of ${amount} was not asked for.`;
    default:
      return 'No deposit is asked for this reservation.';
  }
}

/** The steps open now; the one the company's terms advise comes first. */
export function depositActions(deposit: Deposit): readonly DepositAction[] {
  switch (deposit.status) {
    case 'due':
      return ['take', 'waive'];
    case 'held':
      if (!deposit.outcome) return ['undo'];
      return deposit.outcome === 'keep' ? ['keep', 'return', 'undo'] : ['return', 'keep', 'undo'];
    case 'returned':
    case 'kept':
    case 'waived':
      return ['undo'];
    default:
      return [];
  }
}

export interface DepositForm {
  readonly method: PaidBy;
  readonly reason: string;
  readonly sessionId: string;
  readonly registerId: string;
}

/** Whether money changes hands now, and with which method. */
export function movesMoney(
  deposit: Deposit,
  action: DepositAction,
  method: PaidBy,
): string | undefined {
  if (action === 'take' || action === 'return') return method;
  // An undo sends the money back the way it came.
  if (action === 'undo' && (deposit.status === 'held' || deposit.status === 'returned')) {
    return deposit.paid_with;
  }
  return undefined;
}

export function needsReason(deposit: Deposit, action: DepositAction): boolean {
  if (action === 'waive' || action === 'undo') return true;
  return (action === 'return' || action === 'keep') && deposit.outcome !== action;
}

/** What the form still misses, by field. */
export function depositProblems(
  deposit: Deposit,
  action: DepositAction,
  form: DepositForm,
): { readonly till?: string; readonly reason?: string } {
  return {
    ...(movesMoney(deposit, action, form.method) === 'cash' && !form.sessionId
      ? { till: 'Choose the till.' }
      : {}),
    ...(needsReason(deposit, action) && !form.reason.trim() ? { reason: 'Say why.' } : {}),
  };
}

/** The function and payload of a step, less its idempotency key. */
export function depositRequest(
  id: string,
  deposit: Deposit,
  action: DepositAction,
  form: DepositForm,
): { readonly name: string; readonly payload: Readonly<Record<string, string>> } {
  const reason = form.reason.trim();
  const till: Record<string, string> =
    movesMoney(deposit, action, form.method) === 'cash'
      ? { session_id: form.sessionId, register_id: form.registerId }
      : {};
  switch (action) {
    case 'take':
      return {
        name: 'takeReservationDeposit',
        payload: { id, payment_method: form.method, ...till },
      };
    case 'waive':
      return { name: 'waiveReservationDeposit', payload: { id, reason } };
    case 'undo':
      return { name: 'undoReservationDeposit', payload: { id, reason, ...till } };
    case 'keep':
      return { name: 'settleReservationDeposit', payload: { id, outcome: 'keep', reason } };
    case 'return':
      return {
        name: 'settleReservationDeposit',
        payload: { id, outcome: 'return', reason, payment_method: form.method, ...till },
      };
  }
}
