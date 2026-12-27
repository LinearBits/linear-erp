import { entityNoun, humanize } from '@erp/kit/entity';
import { formatDateTime, formatList, formatPercent, formatQuantity } from '@erp/kit/format';
import type { UiTone } from '@linearbits/sdk/ui';

/**
 * Rules, workflows and their runs in the words of the people who run the shop.
 * The server answers with rule keys, event codes and outcome tokens.
 */

export interface Wording {
  readonly label: string;
  readonly tone: UiTone;
}

/** The rules the ERP has built in, by the titles the server's catalog gives them. */
export const BUILT_IN_RULES: Readonly<Record<string, string>> = {
  'approval.route': 'Approval routing',
  'bookings.cancellation_policy': 'Booking cancellation policy',
  'budgeting.overage_policy': 'Budget overage policy',
  'commissions.calculate': 'Commission calculation',
  'commissions.clawback_policy': 'Commission clawback policy',
  'finance.credit_note_policy': 'Credit note policy',
  'finance.expense_policy': 'Expense policy',
  'finance.payment_allocation': 'Payment allocation',
  'finance.payment_terms': 'Finance payment terms',
  'hr.leave.policy': 'Leave request policy',
  'inventory.adjustment_policy': 'Stock adjustment policy',
  'inventory.reorder.policy': 'Reorder policy',
  'loyalty.calculate': 'Loyalty points calculation',
  'loyalty.validate_redemption': 'Loyalty redemption validation',
  'memberships.tier_policy': 'Membership tier policy',
  'pos.checkout.validate': 'POS checkout validation',
  'pos.overring.policy': 'POS overring policy',
  'pos.return.policy': 'POS return policy',
  'pos.session.close': 'POS session close policy',
  'pos.session.open': 'POS session open policy',
  'pricing.min_price_guard': 'Minimum price guard',
  'pricing.resolve': 'Pricing resolution',
  'promotions.apply': 'Promotion apply',
  'promotions.gift_card.rules': 'Gift card redemption rules',
  'promotions.stack_policy': 'Promotion stack policy',
  'purchasing.po_policy': 'Purchase order policy',
  'receiving.variance_policy': 'Receiving variance policy',
  'reservations.seating_policy': 'Reservation seating policy',
  'rma.eligibility_policy': 'RMA eligibility policy',
  'sales.credit_check': 'Sales credit check',
  'sales.discount_approval': 'Sales discount approval',
  'scheduling.roster_policy': 'Roster labor policy',
  'subscriptions.dunning_policy': 'Subscription dunning policy',
  'support.sla_policy': 'Support SLA policy',
  'tax.determine_rate': 'Tax determination policy',
  'timesheets.overtime_policy': 'Timesheet overtime policy',
  'tips.guard_policy': 'Tips guard & payout policy',
};

const MOMENTS: Readonly<Record<string, string>> = {
  create: 'is created',
  update: 'is changed',
  status: 'changes status',
  archive: 'is archived',
  restore: 'is brought back from the archive',
  void: 'is voided',
  delete: 'is deleted',
};

const EVENT_MOMENTS: Readonly<Record<string, string>> = {
  created: 'create',
  updated: 'update',
  status_changed: 'status',
  archived: 'archive',
  restored: 'restore',
  voided: 'void',
  deleted: 'delete',
};

/** "a sales order", "an invoice", "an RFQ", "a user": by how the word sounds. */
export const withArticle = (noun: string): string =>
  `${/^(?:[aeio]|u(?!ni|s)|r(?:fq|ma)\b)/i.test(noun) ? 'an' : 'a'} ${noun}`;

const spaced = (code: string): string => code.replaceAll(/[._]+/g, ' ').trim();

/** What people call a rule: its title, or where a rule of the company's own stands. */
export function ruleName(key: string, entity?: string): string {
  const title = BUILT_IN_RULES[key];
  if (title) return title;
  const [kind = '', subject = '', moment = ''] = key.split('.');
  if (kind === 'record' && MOMENTS[moment]) {
    const noun = entity?.toLowerCase() === subject ? withArticle(entityNoun(entity)) : 'a record';
    return `Your rule for when ${noun} ${MOMENTS[moment]}`;
  }
  if (kind === 'action' && subject) return `Your rule before: ${entityNoun(subject)}`;
  if (kind === 'custom' && subject) return humanize(subject);
  return humanize(spaced(key));
}

const OUTCOMES: Readonly<Record<string, Wording>> = {
  valid: { label: 'Allowed', tone: 'good' },
  allowed: { label: 'Allowed', tone: 'good' },
  allow: { label: 'Allowed', tone: 'good' },
  accept: { label: 'Accepted', tone: 'good' },
  approved: { label: 'Approved', tone: 'good' },
  auto_approved: { label: 'Approved without asking anyone', tone: 'good' },
  warn: { label: 'Allowed with a warning', tone: 'warn' },
  manager_required: { label: 'Needs a manager', tone: 'warn' },
  require_approval: { label: 'Needs approval', tone: 'warn' },
  rejected: { label: 'Refused', tone: 'bad' },
  refused: { label: 'Refused', tone: 'bad' },
  reject: { label: 'Refused', tone: 'bad' },
  declined: { label: 'Refused', tone: 'bad' },
  block: { label: 'Stopped', tone: 'bad' },
  no_reorder: { label: 'No reorder needed', tone: 'default' },
  applied: { label: 'Applied', tone: 'default' },
};

/** The outcome token a record stores for a rule, in words. */
export function outcomeWords(outcome: string): Wording {
  const token = outcome.trim() || 'applied';
  return OUTCOMES[token.toLowerCase()] ?? { label: humanize(token), tone: 'default' };
}

/** Whose version of a rule decided: "your version 4", "the workspace’s version". */
export function versionWords(source: string, revision: number): string {
  if (source === 'tenant') return 'the workspace’s version';
  return revision > 0 ? `your version ${revision}` : 'your version';
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** The roles a rule asks for: "store manager or accountant". */
export function roleWords(value: unknown): string {
  const roles = Array.isArray(value) ? value.map(text) : text(value).split(',');
  return formatList(
    roles.map((role) => role.replaceAll('_', ' ').trim()),
    'or',
  );
}

const NO_WORDS = new Set(['no', 'false', 'refuse', 'refused', '0']);

const isRefusal = (value: unknown): boolean =>
  value === false || NO_WORDS.has(text(value).toLowerCase());

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const ISO_DATE = /^\d{4}-\d{2}-\d{2}(T.*)?$/;

/** One value a rule filled in; empty for a value only the server can name, such as an id. */
function filledValue(value: unknown): string {
  if (typeof value === 'boolean') return value ? 'yes' : 'no';
  if (typeof value === 'number') return String(value);
  const words = text(value);
  if (!words || UUID.test(words)) return '';
  return (ISO_DATE.test(words) && formatDateTime(words)) || words;
}

/** What a rule filled in: "Priority: high, Customer group". */
function filledWords(set: unknown, label: (field: string) => string): string {
  if (!set || typeof set !== 'object') return '';
  return Object.entries(set)
    .map(([field, value]) => {
      const words = filledValue(value);
      return words ? `${label(field)}: ${words}` : label(field);
    })
    .join(', ');
}

export interface DecisionWording extends Wording {
  readonly detail: string;
}

/** What a rule answered about a record, from its stored run. */
export function decisionWords(
  run: { readonly status: string; readonly output: unknown; readonly error: string },
  label: (field: string) => string = humanize,
): DecisionWording {
  if (run.status === 'error') return { label: 'Could not check', tone: 'bad', detail: run.error };
  const output = (run.output && typeof run.output === 'object' ? run.output : {}) as Record<
    string,
    unknown
  >;
  const message = text(output['message']);
  if (isRefusal(output['allowed'])) return { label: 'Refused', tone: 'bad', detail: message };
  const roles = roleWords(output['require_role']);
  if (roles) return { label: `Only for ${roles}`, tone: 'warn', detail: message };
  const filled = filledWords(output['set'], label);
  if (filled) return { label: 'Filled in', tone: 'accent', detail: filled };
  return { label: 'Allowed', tone: 'good', detail: message };
}

/** One answer of a built-in rule, under the name the server gives it. */
export interface RuleAnswer {
  readonly field: string;
  readonly title: string;
  readonly value: unknown;
}

/** The answers that say yes or no to what was asked. */
const VERDICTS: ReadonlySet<string> = new Set(['allowed', 'approved', 'valid']);

/** The value of an answer; empty for one only the server can name. */
function answerValue({ field, value }: RuleAnswer): string {
  if (typeof value === 'number') {
    return /_(?:pct|percent)$/.test(field) ? formatPercent(value, 2) : formatQuantity(value);
  }
  return field.endsWith('_role') ? roleWords(value) : filledValue(value).replaceAll('_', ' ');
}

/** What a built-in rule answered about a record: "Refused", "Days to pay: 15". */
export function answerWords(answers: readonly RuleAnswer[]): DecisionWording {
  const verdict = answers.find(({ field }) => VERDICTS.has(field));
  const outcome: Wording = !verdict
    ? { label: 'Answered', tone: 'default' }
    : isRefusal(verdict.value)
      ? { label: 'Refused', tone: 'bad' }
      : { label: 'Allowed', tone: 'good' };
  const others = answers.flatMap((answer) => {
    const words = answer === verdict ? '' : answerValue(answer);
    return words ? [`${answer.title}: ${words}`] : [];
  });
  return { ...outcome, detail: others.join(' · ') };
}

/** Events whose code does not read as a sentence. */
const EVENTS: Readonly<Record<string, string>> = {
  'approval.decided': 'When a request for approval is approved or rejected',
  'approval.escalated': 'When a request for approval is passed on to somebody else',
  'approval.reminded': 'When the approvers of a request are reminded',
  'approval.requested': 'When somebody asks for approval',
  'auth.login.failed': 'When a sign-in fails',
  'auth.login.succeeded': 'When somebody signs in',
  'auth.logout': 'When somebody signs out',
  'auth.mfa.required': 'When a sign-in needs a second step',
  'auth.refresh.reuse': 'When a sign-in that has ended is used again',
  'auth.session.timeout': 'When a sign-in times out',
  'budget.warning': 'When a budget is nearly used up',
  'company.provisioned': 'When a company is set up',
  'invoice.became_overdue': 'When an invoice becomes overdue',
  'invoice.overdue': 'Every day while an invoice is overdue',
  'leave.requested': 'When somebody asks for leave',
  'loyalty.tier_changed': 'When a customer moves to another loyalty tier',
  'payment.failed': 'When a payment fails',
  'pos.cash.adjusted': 'When cash in a till is adjusted',
  'pos.session.closed': 'When a till is closed',
  'pos.session.force_closed': 'When a manager closes a till by force',
  'pos.session.opened': 'When a till is opened',
  'pos.session.variance_exceeded': 'When a till is over or short by more than allowed',
  'promotion.expired': 'When a promotion ends',
  'promotion.launched': 'When a promotion starts',
  'quotation.expired': 'When a quotation expires',
  'sale.discount.applied': 'When a cashier gives a discount',
  'session.closed': 'When a sign-in ends',
  'session.opened': 'When a sign-in starts',
  'stock.adjusted': 'When stock is adjusted',
  'stock.low': 'When stock runs low',
  'stock.updated': 'When the stock of a product changes',
  'support_case.sla_breached': 'When a support case is solved late',
  'task.overdue': 'When a task is overdue',
  'ticket.sla_breached': 'When a ticket is answered or solved late',
  'transaction.voided': 'When a sale, an invoice or a payment is voided',
  'workflow.run.completed': 'When a workflow has finished',
  'workflow.run.failed': 'When a workflow fails',
};

/** What events call the record they are about, where its screens call it something else. */
const EVENT_SUBJECTS: Readonly<Record<string, string>> = {
  journal: 'journal_entry',
  leave: 'leave_request',
  order: 'purchase_order',
  rma: 'rma_request',
};

/** `product.price_changed`: the subject has something that changed. */
const PART_CHANGED = /^([a-z_]+)\.([a-z_]+)_(changed|exceeded)$/;

/** An event of an app in words: "When an RFQ is sent". */
function eventWords(event: string, entity: string | undefined): string {
  const [, whose = '', part = '', change = ''] = PART_CHANGED.exec(event) ?? [];
  if (whose && part !== 'status')
    return `When the ${spaced(part)} of ${withArticle(spaced(whose))} ${change === 'changed' ? 'changes' : 'is exceeded'}`;
  const cut = event.lastIndexOf('.');
  if (cut < 0) return humanize(spaced(event));
  const subject = event.slice(0, cut);
  const happened = event.slice(cut + 1);
  const noun =
    subject === 'entity'
      ? entity
        ? entityNoun(entity)
        : 'record'
      : spaced(EVENT_SUBJECTS[subject] ?? subject);
  const moment = MOMENTS[EVENT_MOMENTS[happened] ?? ''];
  if (moment) return `When ${withArticle(noun)} ${moment}`;
  return /ed$|^(?:paid|sent)$/.test(happened)
    ? `When ${withArticle(noun)} is ${spaced(happened)}`
    : humanize(spaced(event));
}

/** What starts a workflow, for the records of `entity`: "When a sales order is confirmed". */
export function triggerWords(trigger: string, entity?: string): string {
  const event = trigger.trim().toLowerCase();
  if (!event || event === 'manual') return 'Started by hand';
  if (event === 'scheduled' || event.startsWith('cron.')) return 'On a schedule';
  if (/^(?:http_)?webhook(?:\.received)?$/.test(event)) return 'When another system calls it';
  return (EVENTS[event] ?? eventWords(event, entity)).replaceAll(/\b(?:rfq|rma)\b/g, (letters) =>
    letters.toUpperCase(),
  );
}

export interface RunWording extends Wording {
  /** Still moving. */
  readonly live: boolean;
}

const RUNS: Readonly<Record<string, RunWording>> = {
  pending: { label: 'Queued', tone: 'accent', live: true },
  submitted: { label: 'Queued', tone: 'accent', live: true },
  executing: { label: 'Running', tone: 'accent', live: true },
  waiting: { label: 'Waiting', tone: 'warn', live: true },
  paused: { label: 'Waiting', tone: 'warn', live: true },
  completed: { label: 'Succeeded', tone: 'good', live: false },
  error: { label: 'Failed', tone: 'bad', live: false },
  exhausted: { label: 'Failed', tone: 'bad', live: false },
  cancelled: { label: 'Cancelled', tone: 'default', live: false },
  skipped: { label: 'Skipped', tone: 'default', live: false },
};

/** The state of a workflow run, as the run history words it. */
export function runWords(status: unknown): RunWording {
  const raw = text(status).toLowerCase();
  return RUNS[raw] ?? { label: humanize(raw) || 'Unknown', tone: 'default', live: false };
}
