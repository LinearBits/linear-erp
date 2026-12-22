/**
 * Settings → Getting started: the first steps for a new business, each ticked
 * from the company's real data (never by hand) and each a link to the screen
 * that does it. A step whose app is off, or whose screen the viewer cannot
 * open, is left out.
 */

export type StepId =
  | 'profile'
  | 'apps'
  | 'accounts'
  | 'product'
  | 'stock'
  | 'opening'
  | 'customer'
  | 'sale'
  | 'team';

export interface SetupStep {
  readonly id: StepId;
  readonly title: string;
  readonly description: string;
  readonly actionLabel: string;
  readonly optional?: true;
}

export const SETUP_STEPS: readonly SetupStep[] = [
  {
    id: 'profile',
    title: 'Complete your company profile',
    description: 'Add the address and phone. They print on receipts and invoices.',
    actionLabel: 'Open profile',
  },
  {
    id: 'apps',
    title: 'Choose your apps',
    description: 'Turn on what your business runs: the till, stock, purchasing, payroll…',
    actionLabel: 'Open apps',
    optional: true,
  },
  {
    id: 'accounts',
    title: 'Check your default accounts',
    description: 'Review the accounts used when you post sales, bills and stock movements.',
    actionLabel: 'Open finance settings',
  },
  {
    id: 'product',
    title: 'Add your first product',
    description: 'Give it a price so it can be sold at the till or on an invoice.',
    actionLabel: 'Add a product',
  },
  {
    id: 'stock',
    title: 'Record your opening stock',
    description: 'Add the quantities you already have, if you stock products.',
    actionLabel: 'Adjust stock',
    optional: true,
  },
  {
    id: 'opening',
    title: 'Bring in your opening balances',
    description: 'If you switch from other books: your account balances and unpaid invoices.',
    actionLabel: 'Open opening balances',
    optional: true,
  },
  {
    id: 'customer',
    title: 'Add your first customer',
    description: 'Add the contact you will address your first invoice to.',
    actionLabel: 'Add a customer',
  },
  {
    id: 'sale',
    title: 'Make your first sale',
    description: 'Ring up a sale at the till or invoice a customer.',
    actionLabel: 'Start selling',
  },
  {
    id: 'team',
    title: 'Invite your team',
    description: 'Give each cashier, clerk and manager their own sign-in.',
    actionLabel: 'Invite people',
    optional: true,
  },
];

/** What the data says: true done, false not yet, null could not be read. */
export type SetupFacts = Readonly<Partial<Record<StepId, boolean | null>>>;

export interface ChecklistItem extends SetupStep {
  readonly done: boolean | null;
}

/** The steps this viewer and tenant can do, ticked from `facts`. */
export function resolveChecklist(
  facts: SetupFacts,
  isAvailable: (step: SetupStep) => boolean,
): ChecklistItem[] {
  return SETUP_STEPS.filter(isAvailable).map((step) => ({ ...step, done: facts[step.id] ?? null }));
}

export interface ChecklistProgress {
  readonly done: number;
  readonly total: number;
  /** 0–100, whole. */
  readonly percent: number;
  /** The first step not done yet, to suggest next. */
  readonly next: StepId | null;
}

export function checklistProgress(items: readonly ChecklistItem[]): ChecklistProgress {
  const required = items.filter((item) => !item.optional);
  const done = required.filter((item) => item.done === true).length;
  return {
    done,
    total: required.length,
    percent: required.length === 0 ? 0 : Math.round((done / required.length) * 100),
    next: required.find((item) => item.done === false)?.id ?? null,
  };
}

/** Receipts can say where the business is and how to call it. */
export function isCompanyProfileComplete(
  company: Readonly<Record<string, unknown>> | null | undefined,
): boolean {
  const filled = (key: string) => typeof company?.[key] === 'string' && company[key].trim() !== '';
  return filled('address') && filled('phone');
}

/** A second company member or a pending invitation means the owner has started inviting a team. */
export function hasTeam(memberCount: number | null, pendingInvites: number | null): boolean | null {
  if ((memberCount ?? 0) >= 2 || (pendingInvites ?? 0) >= 1) return true;
  return memberCount === null || pendingInvites === null ? null : false;
}

export function anySale(counts: readonly (number | null)[]): boolean | null {
  if (counts.some((count) => count !== null && count > 0)) return true;
  return counts.every((count) => count === 0) ? false : null;
}
