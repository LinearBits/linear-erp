import { erpModulePath } from '@erp/erpPaths';
import { recordPaymentPath } from './links';

/**
 * The collections worklist (`getCollectionsWorklist`): the customers with
 * receivables past due, the money that has waited longest first.
 */

export type CollectionStage =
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

/** The last reminder emailed to a customer. */
export interface LastNotice {
  readonly stage: NoticeStage;
  readonly automatic: boolean;
  readonly at: string;
}

/** A call or message about late payment in the customer's log. */
export interface CollectionContact {
  readonly customer_id: string;
  readonly channel: string;
  readonly outcome: ContactOutcome;
  readonly promised_date?: string;
  readonly note?: string;
  readonly by?: string;
  readonly at: string;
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
  readonly last_notice?: LastNotice | undefined;
  readonly last_contact?: CollectionContact | undefined;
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
  /** The company has reminders emailed by themselves. */
  readonly automatic: boolean;
}

/** The stages a customer is written to at, mildest first. */
export const NOTICE_STAGES = ['reminder', 'second_notice', 'final_notice'] as const;
export type NoticeStage = (typeof NOTICE_STAGES)[number];

/** What came of a call or message, as the server keeps it. */
export const CONTACT_OUTCOMES = [
  ['promised', 'Promised to pay'],
  ['disputed', 'Says the invoice is wrong'],
  ['no_answer', 'No answer'],
  ['other', 'Something else'],
] as const;
export type ContactOutcome = (typeof CONTACT_OUTCOMES)[number][0];

export const CONTACT_CHANNELS = [
  ['call', 'Phone call'],
  ['whatsapp', 'WhatsApp'],
  ['sms', 'Text message'],
  ['email', 'Email'],
  ['visit', 'Visit'],
  ['other', 'Other'],
] as const;

/** An invoice a reminder asks for, in its own currency. */
interface NoticeTotal {
  readonly currency: string;
  readonly overdue: number;
  readonly credits: number;
  readonly invoices: readonly OverdueDoc[];
}

/** The reminder as it would go out (`previewCollectionNotice`). */
export interface NoticeDraft {
  readonly customer_id: string;
  readonly customer_name: string;
  readonly stage: NoticeStage;
  readonly days_overdue: number;
  readonly to: string;
  readonly subject: string;
  readonly message: string;
  readonly totals: readonly NoticeTotal[];
  readonly email_ready: boolean;
}

/** A reminder kept in the customer's history (`getCollectionHistory`). */
export interface CollectionNotice {
  readonly id: string;
  readonly stage: NoticeStage;
  readonly to_email: string;
  readonly message: string;
  readonly automatic: boolean;
  readonly status: 'sending' | 'sent' | 'failed';
  readonly sent_at?: string;
  readonly created_at: string;
}

export interface CollectionHistory {
  readonly notices: readonly CollectionNotice[];
  readonly contacts: readonly CollectionContact[];
}

export interface HistoryLine {
  readonly key: string;
  readonly at: string;
  readonly title: string;
  readonly detail: string;
  readonly problem: boolean;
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

const NOTICE_STATUS: Readonly<Record<CollectionNotice['status'], string>> = {
  sent: '',
  failed: ' was not delivered',
  sending: ' may not have been delivered',
};

/** What came of a contact, with the day promised when there is one. */
export function outcomeLabel(
  contact: Pick<CollectionContact, 'outcome' | 'promised_date'>,
  day: (iso: string) => string,
): string {
  const label = CONTACT_OUTCOMES.find(([value]) => value === contact.outcome)?.[1] ?? 'Contacted';
  return contact.promised_date ? `${label} by ${day(contact.promised_date)}` : label;
}

/** The newest of the last reminder and the last contact, for the worklist. */
export function lastTouch(
  account: Pick<CollectionAccount, 'last_notice' | 'last_contact'>,
  day: (iso: string) => string,
): { readonly at: string; readonly text: string } | null {
  const { last_notice: notice, last_contact: contact } = account;
  if (contact && (!notice || Date.parse(contact.at) >= Date.parse(notice.at))) {
    return { at: contact.at, text: outcomeLabel(contact, day) };
  }
  return notice ? { at: notice.at, text: `${stageCopy(notice.stage).label} sent` } : null;
}

/** The reminders and the contacts as one list, newest first. */
export function historyLines(
  history: CollectionHistory,
  day: (iso: string) => string,
): HistoryLine[] {
  const channel = (value: string) =>
    CONTACT_CHANNELS.find(([code]) => code === value)?.[1] ?? 'Contact';
  return [
    ...history.notices.map((notice) => ({
      key: notice.id,
      at: notice.sent_at ?? notice.created_at,
      title: `${stageCopy(notice.stage).label}${NOTICE_STATUS[notice.status]}`,
      detail: [notice.to_email, notice.automatic ? 'Sent automatically' : 'Sent by a person']
        .filter(Boolean)
        .join(' · '),
      problem: notice.status !== 'sent',
    })),
    ...history.contacts.map((contact, index) => ({
      key: `contact-${contact.at}-${index}`,
      at: contact.at,
      title: outcomeLabel(contact, day),
      detail: [channel(contact.channel), contact.by, contact.note].filter(Boolean).join(' · '),
      problem: contact.outcome === 'disputed',
    })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

/** The stage to offer for an account: the last one is written as a final notice. */
export function noticeStageFor(stage: string): NoticeStage {
  if (stage === 'escalate') return 'final_notice';
  return NOTICE_STAGES.find((s) => s === stage) ?? 'reminder';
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
