import { erpModulePath } from '@erp/erpPaths';
import { recordPaymentPath } from './links';

/**
 * The collections worklist (`getCollectionsWorklist`): the customers with
 * receivables past due, the money that has waited longest first.
 */

type CollectionStage =
  | 'current'
  | 'grace'
  | 'reminder'
  | 'second_notice'
  | 'final_notice'
  | 'escalate';

export interface CollectionPolicy {
  readonly reminder_days: number;
  readonly second_notice_days: number;
  readonly final_notice_days: number;
  readonly escalate_days: number;
}

export interface OverdueDoc {
  readonly id: string;
  readonly number: string;
  readonly due: string;
  readonly days_overdue: number;
  readonly amount: number;
}

export interface CollectionAccount {
  readonly party_id: string;
  readonly name: string;
  readonly email: string;
  readonly phone: string;
  readonly over_credit_limit: boolean;
  readonly outstanding: number;
  readonly overdue: number;
  readonly not_yet_due: number;
  /** Credit notes and unapplied payments taken off the oldest invoices. */
  readonly credits: number;
  readonly oldest_due: string;
  readonly days_overdue: number;
  readonly overdue_docs: number;
  readonly open_docs: number;
  readonly stage: CollectionStage;
  readonly weight: number;
  readonly invoices: readonly OverdueDoc[];
}

export interface StageTotal {
  readonly stage: CollectionStage;
  readonly accounts: number;
  readonly overdue: number;
}

export interface CollectionSummary {
  readonly outstanding: number;
  readonly overdue: number;
  readonly overdue_share: number;
  readonly accounts: number;
  readonly overdue_accounts: number;
  /** Days overdue weighted by the money overdue. */
  readonly average_days_overdue: number;
  readonly stages: readonly StageTotal[];
}

export interface CollectionsWorklist {
  readonly as_of: string;
  readonly policy: CollectionPolicy;
  readonly summary: CollectionSummary;
  readonly accounts: readonly CollectionAccount[];
  readonly truncated: boolean;
}

type Tone = 'good' | 'accent' | 'warn' | 'bad' | 'muted';

const STAGES: Readonly<
  Record<CollectionStage, { readonly label: string; readonly action: string; readonly tone: Tone }>
> = {
  current: { label: 'Not due', action: 'Nothing to do yet.', tone: 'muted' },
  grace: {
    label: 'Just past due',
    action: 'Nothing yet: the first reminder is not due.',
    tone: 'muted',
  },
  reminder: { label: 'Reminder', action: 'Send a friendly reminder.', tone: 'accent' },
  second_notice: {
    label: 'Second notice',
    action: 'Call, and send a firmer notice.',
    tone: 'warn',
  },
  final_notice: {
    label: 'Final notice',
    action: 'Send a final notice and agree a payment date.',
    tone: 'bad',
  },
  escalate: {
    label: 'Escalate',
    action: 'Put the account on hold and hand it over.',
    tone: 'bad',
  },
};

export function stageCopy(stage: string) {
  return STAGES[stage as CollectionStage] ?? { label: stage, action: '', tone: 'muted' as const };
}

/** The stages with overdue accounts in them, mildest first. */
export function activeStages(summary: CollectionSummary): StageTotal[] {
  return summary.stages.filter((s) => s.stage !== 'current' && s.accounts > 0);
}

/** "20 days", "1 day". */
export function daysLabel(days: number): string {
  return days === 1 ? '1 day' : `${days} days`;
}

/** When each stage starts, for the page's footnote. */
export function policyNote(policy: CollectionPolicy): string {
  return `Reminder from day ${policy.reminder_days} past due, second notice from day ${policy.second_notice_days}, final notice from day ${policy.final_notice_days}, escalation from day ${policy.escalate_days}.`;
}

/** The name to show for an account: invoices that name no customer are one account. */
export function accountName(account: { readonly party_id: string; readonly name: string }): string {
  if (!account.party_id) return 'No customer on the invoice';
  return account.name || 'Unnamed customer';
}

/** The customer's profile screen. */
export function customerPath(partyId: string): string {
  return `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(partyId)}`;
}

/**
 * The record-payment form opened for one overdue invoice of the account. No
 * amount is filled in: the worklist's figure is in the company currency with
 * the customer's credits taken off, which is not what a payment in the
 * invoice's own currency is entered as.
 */
export function payInvoicePath(
  account: Pick<CollectionAccount, 'party_id'>,
  doc: OverdueDoc,
): string {
  return recordPaymentPath('receivable', { id: doc.id, party_id: account.party_id, amount: 0 });
}
