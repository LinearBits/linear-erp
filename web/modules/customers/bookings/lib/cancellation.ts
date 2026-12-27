import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';

/** Where the fee or refund of a cancelled or missed booking stands. Nothing is asked when it is empty. */
export const CANCELLATION_STATUS: readonly ErpFieldOption[] = [
  { value: 'open', label: 'To decide', tone: 'warn' },
  { value: 'settled', label: 'Settled', tone: 'good' },
  { value: 'waived', label: 'Let go', tone: 'neutral' },
];

export type CancellationWay = 'fee_invoice' | 'credit_note' | 'sale_return';

/** What `getBookingCancellation` answers. Amounts are written as the document's prices are. */
export interface Cancellation {
  readonly status?: string;
  /** The customer did not come. The fee is the company's no-show fee, or its cancellation rule's (`by_rule`). */
  readonly no_show?: boolean;
  readonly by_rule?: boolean;
  /** How it is settled; unset once nothing is left to decide. */
  readonly way?: CancellationWay;
  readonly billed: number;
  readonly keep: number;
  readonly give_back: number;
  readonly currency: string;
  readonly document_number?: string;
  readonly sale_id?: string;
  readonly settled_by?: CancellationWay;
  readonly settled_number?: string;
  readonly customer_id?: string;
  readonly note?: string;
  /** The reason the company's rule gives for what it asks. */
  readonly reason?: string;
  /** The customer moved the booking late before they cancelled it: the terms of that move count. */
  readonly late_move?: boolean;
}

export type Outcome = 'apply' | 'forgive' | 'close' | 'reopen';

export interface SettleForm {
  readonly reason: string;
  readonly sessionId: string;
  readonly registerId: string;
}

export function cancellationStatus(record: ErpRecord | null | undefined): string {
  return String(record?.['cancellation_status'] ?? '').toLowerCase();
}

/** Whether the customer did not come to this booking. */
export function isNoShow(record: ErpRecord | null | undefined): boolean {
  return String(record?.['status'] ?? '').toLowerCase() === 'no_show';
}

/** The heading over a booking's fee and refund. */
export function feeHeading(record: ErpRecord | null | undefined): string {
  return isNoShow(record) ? 'No-show fee and refund' : 'Cancellation fee and refund';
}

export function useCancellation(appointmentId: string) {
  return useErpResource(appointmentId ? `bookings:cancellation:${appointmentId}` : null, (signal) =>
    callErpFunction<Cancellation>('getBookingCancellation', { id: appointmentId }, signal),
  );
}

/** Everything settling a cancellation changes. */
export function invalidateAfterSettling() {
  for (const prefix of [
    'bookings:',
    'finance:refundable-credit:',
    'entity:Appointment:',
    'entity:Invoice:',
    'entity:Payment:',
    'entity:Return:',
    'entity:Sale:',
  ]) {
    invalidateErpResources(prefix);
  }
}

/** Where the money stands, in a sentence or two. */
export function cancellationText(c: Cancellation): string {
  const keep = formatMoney(c.keep, c.currency);
  const back = formatMoney(c.give_back, c.currency);
  const billed = `${formatMoney(c.billed, c.currency)} billed on ${c.document_number ?? 'its document'}`;
  const fee = c.no_show ? 'no-show fee' : 'fee';
  if (!c.status) {
    return c.no_show
      ? 'No fee and no refund. Your company charges nothing for a missed appointment; you set the no-show fee in Settings, under Bookings.'
      : 'No fee and no refund. They are worked out when an appointment is cancelled, from your own cancellation rule.';
  }
  if (c.status === 'open') {
    const settings = c.no_show && !c.by_rule;
    if (c.way === 'fee_invoice') {
      return settings
        ? `The customer did not come, and your no-show fee is ${keep}. It could not be billed on its own, so nothing is charged until you do it here.`
        : `Your cancellation rule asks a ${fee} of ${keep}. Nothing is charged until you do it here.`;
    }
    return settings
      ? `The customer did not come. Your no-show fee keeps ${keep} and gives ${back} back of the ${billed}. Nothing is given back until you do it here. Tax follows that document.`
      : `Your cancellation rule keeps ${keep} and gives ${back} back of the ${billed}. Tax follows that document.`;
  }
  if (c.settled_by === 'fee_invoice') {
    return c.status === 'waived'
      ? `The ${fee} of ${keep} on ${c.settled_number ?? 'its invoice'} was credited.`
      : `The ${fee} of ${keep} is on invoice ${c.settled_number ?? ''}`.trim() + '.';
  }
  if (c.settled_by) {
    const paper = c.settled_by === 'credit_note' ? 'credit note' : 'return';
    return (
      `${back} was given back on ${paper} ${c.settled_number ?? ''}`.trim() + `, of the ${billed}.`
    );
  }
  if (c.billed > 0) {
    return `${c.give_back > 0 ? `${back} was` : 'Nothing is'} given back of the ${billed}.`;
  }
  return `The ${fee} of ${keep} was let go.`;
}

/** Why the company's rule asks what it asks, or '' when it gives no reason. */
export function cancellationWhy(c: Cancellation): string {
  if (!c.status) return '';
  const reason = c.reason ? `Reason: ${c.reason}.` : '';
  const moved = c.late_move
    ? 'The customer moved this booking late before they cancelled it, so what that move costs counts.'
    : '';
  return [reason, moved].filter(Boolean).join(' ');
}

/** The decisions open now; what the rule says comes first. */
export function outcomes(c: Cancellation): readonly Outcome[] {
  if (c.status === 'waived') return c.settled_by ? [] : ['reopen'];
  if (c.status !== 'open' || !c.way) return [];
  if (c.way === 'fee_invoice') return ['apply', 'forgive'];
  if (c.give_back <= 0) return ['apply', 'forgive'];
  return c.keep > 0 ? ['apply', 'forgive', 'close'] : ['apply', 'close'];
}

export function outcomeLabel(c: Cancellation, outcome: Outcome): string {
  switch (outcome) {
    case 'apply':
      if (c.way === 'fee_invoice') return `Charge ${formatMoney(c.keep, c.currency)}`;
      return c.give_back > 0
        ? `Give ${formatMoney(c.give_back, c.currency)} back`
        : `Keep ${formatMoney(c.keep, c.currency)}`;
    case 'forgive':
      return c.way === 'fee_invoice' ? 'Let the fee go' : 'Give all of it back';
    case 'close':
      return 'Give nothing back';
    case 'reopen':
      return 'Decide again';
  }
}

/** Whether the decision pays money back at the till. */
export function returnsAtTill(c: Cancellation, outcome: Outcome): boolean {
  if (c.way !== 'sale_return') return false;
  return outcome === 'forgive' || (outcome === 'apply' && c.give_back > 0);
}

/** The permission a decision needs beyond editing the booking. */
export function outcomePermission(c: Cancellation, outcome: Outcome): string | null {
  if (outcome === 'close' || outcome === 'reopen') return null;
  if (c.way === 'fee_invoice') return outcome === 'apply' ? 'invoices:create' : null;
  return c.way === 'sale_return' ? 'returns:create' : 'invoices:create';
}

export function settleRequest(
  id: string,
  c: Cancellation,
  outcome: Outcome,
  form: SettleForm,
): Readonly<Record<string, string>> {
  const reason = form.reason.trim();
  return {
    id,
    // The word a workflow step and the company's rule on this action read.
    outcome: `${outcome}_cancellation`,
    ...(reason ? { reason } : {}),
    ...(returnsAtTill(c, outcome) && form.sessionId
      ? { session_id: form.sessionId, register_id: form.registerId }
      : {}),
  };
}
