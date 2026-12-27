import { isCustomRule, isHookRule, type LogicRule } from './logicCatalog';

/** When a rule is asked and what runs for it today, as a shop owner would say it. */

/** When the ERP asks each rule that comes with it. */
const BUILT_IN_MOMENTS: Readonly<Record<string, string>> = {
  'approval.route': 'When a record is sent for approval',
  'bookings.cancellation_policy': 'When a booking is canceled, moved or missed',
  'budgeting.overage_policy': 'When spending reaches a budget’s warning or limit',
  'commissions.calculate': 'When a sale earns commission',
  'commissions.clawback_policy':
    'When a sale that earned commission is returned, credited or voided',
  'finance.credit_note_policy': 'When a credit note is issued',
  'finance.expense_policy': 'When an expense is submitted',
  'finance.payment_allocation': 'When a payment is applied to open invoices or bills',
  'finance.payment_terms': 'When a sales invoice gets its due date',
  'hr.leave.policy': 'When somebody asks for leave',
  'inventory.adjustment_policy': 'When stock is adjusted, counted or written off',
  'inventory.reorder.policy': 'When stock is checked for reordering',
  'loyalty.calculate': 'When a sale or a paid invoice earns points',
  'loyalty.validate_redemption': 'When a customer pays with points',
  'memberships.tier_policy': 'When a member’s tier is worked out or a membership is renewed',
  'pos.checkout.validate': 'When a sale is paid at the till',
  'pos.overring.policy': 'When a sale is voided, a price changed or a discount given at the till',
  'pos.return.policy': 'When goods are returned at the till',
  'pos.session.close': 'When a till is closed',
  'pos.session.open': 'When a till is opened',
  'pricing.min_price_guard': 'When something is sold or quoted below its lowest price',
  'pricing.resolve': 'When the price of an item is worked out',
  'promotions.apply': 'When promotions are applied to a cart',
  'promotions.gift_card.rules': 'When a gift card is used to pay',
  'promotions.stack_policy': 'When several promotions meet in one cart',
  'purchasing.po_policy': 'When a purchase order is submitted',
  'receiving.variance_policy': 'When a delivery differs from its purchase order',
  'reservations.seating_policy': 'When a table is reserved',
  'rma.eligibility_policy': 'When a customer asks to send goods back',
  'sales.credit_check': 'When an order is placed on account',
  'sales.discount_approval': 'When a discount is given on a sale',
  'scheduling.roster_policy': 'When a shift is planned',
  'subscriptions.dunning_policy': 'When an invoice of a subscription is not paid',
  'support.sla_policy': 'When a ticket or a case is opened or changed',
  'tax.determine_rate': 'When the tax of a sale or a purchase is worked out',
  'timesheets.overtime_policy': 'When a timesheet is submitted',
  'tips.guard_policy': 'When a tip is added or paid out',
};

/** The moment a rule decides at; empty when only its description says. */
export function ruleWhen(rule: Pick<LogicRule, 'key' | 'hook'>): string {
  if (rule.hook) return rule.hook.when;
  if (isCustomRule(rule.key)) return 'When a workflow asks it';
  return BUILT_IN_MOMENTS[rule.key] ?? '';
}

/** Whether the company made the rule, rather than changing one that comes with the ERP. */
export const isOwnRule = (rule: Pick<LogicRule, 'key'>): boolean =>
  isHookRule(rule.key) || isCustomRule(rule.key);

/** Whose version of a rule decides today. */
export type RuleRuns = 'own' | 'workspace' | 'erp' | 'nothing';

export function ruleRuns(rule: Pick<LogicRule, 'key' | 'source' | 'published'>): RuleRuns {
  if (rule.source === 'company') {
    if (rule.published) return 'own';
    return isOwnRule(rule) ? 'nothing' : 'erp';
  }
  if (!rule.published) return 'nothing';
  return rule.source === 'tenant' ? 'workspace' : 'erp';
}

/**
 * Rules whose standard version is an example to start from: the ERP acts only
 * on a version that the company or its workspace wrote.
 */
const EXAMPLES: ReadonlySet<string> = new Set([
  'bookings.cancellation_policy',
  'memberships.tier_policy',
  'pricing.resolve',
  'reservations.seating_policy',
  'subscriptions.dunning_policy',
  'timesheets.overtime_policy',
  'tips.guard_policy',
]);

/** Whether nobody wrote the rule yet and what it comes with is an example, so nothing of it decides. */
export const isOnlyExample = (rule: Pick<LogicRule, 'key' | 'source' | 'published'>): boolean =>
  EXAMPLES.has(rule.key) && ruleRuns(rule) === 'erp';

/** Whether the company has work on the rule that does not decide anything yet. */
export function hasUnpublishedWork(
  rule: Pick<LogicRule, 'source' | 'published' | 'hasUnpublishedChanges'>,
): boolean {
  return rule.source === 'company' && (rule.hasUnpublishedChanges || !rule.published);
}

/** What of a rule says whose version runs. */
export type RuleStanding = Pick<
  LogicRule,
  'key' | 'source' | 'published' | 'hasUnpublishedChanges'
>;

/** What runs, in one sentence. */
export function ruleRunsSentence(rule: Omit<RuleStanding, 'hasUnpublishedChanges'>): string {
  switch (ruleRuns(rule)) {
    case 'own':
      return isOwnRule(rule)
        ? 'This rule is on.'
        : 'Your version runs instead of the standard one.';
    case 'workspace':
      return 'The version your workspace set for all its companies runs.';
    case 'erp':
      if (isOnlyExample(rule)) {
        return rule.source === 'company'
          ? 'Nothing here decides yet. Yours is a draft until you publish it.'
          : 'Nothing here decides yet. The standard version is an example to start from.';
      }
      return rule.source === 'company'
        ? 'The standard version runs. Yours is a draft until you publish it.'
        : 'The standard version runs, the one that comes with the ERP.';
    case 'nothing':
      return isOwnRule(rule)
        ? 'This rule is off. It decides nothing until you publish it.'
        : 'Nothing runs for this rule.';
  }
}

export interface StandingChip {
  readonly label: string;
  readonly tone: 'good' | 'warn' | 'default';
}

const RUNS_CHIP: Readonly<Record<RuleRuns, StandingChip>> = {
  own: { label: 'Your version', tone: 'good' },
  workspace: { label: 'The workspace’s version', tone: 'default' },
  erp: { label: 'Standard version', tone: 'default' },
  nothing: { label: 'Off', tone: 'default' },
};

/** How a rule stands, at a glance: whether it decides, whose version does, and what waits. */
export function standingChips(
  rule: RuleStanding,
  { asked = true, waiting = false }: { readonly asked?: boolean; readonly waiting?: boolean } = {},
): StandingChip[] {
  const runs = ruleRuns(rule);
  const first: StandingChip =
    runs !== 'nothing' && !asked
      ? { label: 'Switched off', tone: 'warn' }
      : runs === 'own' && isOwnRule(rule)
        ? { label: 'On', tone: 'good' }
        : isOnlyExample(rule)
          ? { label: 'Only an example', tone: 'default' }
          : RUNS_CHIP[runs];
  if (waiting) return [first, { label: 'Waits for approval', tone: 'warn' }];
  return runs !== 'nothing' && hasUnpublishedWork(rule)
    ? [first, { label: 'Changes not published', tone: 'warn' }]
    : [first];
}

export type RuleShow = '' | 'own' | 'erp' | 'draft';

const SHOWS: Readonly<Record<RuleShow, (rule: LogicRule) => boolean>> = {
  '': () => true,
  own: (rule) => rule.source === 'company',
  erp: (rule) => rule.source !== 'company',
  draft: hasUnpublishedWork,
};

export const countRules = (rules: readonly LogicRule[], show: RuleShow): number =>
  rules.filter(SHOWS[show]).length;

/** The rules `show` lists that hold every word of the search, in what is on the screen or in their key. */
export function filterRules(
  rules: readonly LogicRule[],
  show: RuleShow,
  query: string,
  appTitle: (module: string) => string = (module) => module,
): LogicRule[] {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return rules.filter((rule) => {
    if (!SHOWS[show](rule)) return false;
    const shown = [rule.title, ruleWhen(rule), rule.description, appTitle(rule.module), rule.key]
      .join(' ')
      .toLowerCase();
    return words.every((word) => shown.includes(word));
  });
}
