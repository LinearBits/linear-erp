import type { Product, ProjectSettings } from '../../lib/types';
import { chargedPrice, formatMoney, parsePriceInput, toWesternDigits } from '../../lib/pricing';
import { formatOfferDate } from '../../lib/dates';
import {
  adjustmentIssue,
  isUsableMinor,
  MAX_RAISE_PERCENT,
  type BulkPricingPlan,
  type PriceAdjustment,
  type SkipReason,
} from '../../lib/bulkPricing';
import { plural } from '../sheet/sheetPreviewModel';

export type AdjustAction =
  | 'lower-percent'
  | 'raise-percent'
  | 'lower-amount'
  | 'raise-amount'
  | 'set'
  | 'start-sale'
  | 'set-dates'
  | 'end-sale'
  | 'revert';

export type SaleMode = 'percent' | 'amount' | 'price';

export const ADJUST_ACTION_GROUPS: ReadonlyArray<{
  label: string;
  actions: ReadonlyArray<{ value: AdjustAction; label: string }>;
}> = [
  {
    label: 'Change prices',
    actions: [
      { value: 'lower-percent', label: 'Lower by percent' },
      { value: 'raise-percent', label: 'Raise by percent' },
      { value: 'lower-amount', label: 'Lower by amount' },
      { value: 'raise-amount', label: 'Raise by amount' },
      { value: 'set', label: 'Set a price' },
    ],
  },
  {
    label: 'Sales',
    actions: [
      { value: 'start-sale', label: 'Start a sale' },
      { value: 'set-dates', label: 'Set offer end date' },
      { value: 'end-sale', label: 'End sale, keep current price' },
      { value: 'revert', label: 'Revert to was price' },
    ],
  },
];

export const SALE_MODES: ReadonlyArray<{ value: SaleMode; label: string }> = [
  { value: 'percent', label: '% off' },
  { value: 'amount', label: 'Amount off' },
  { value: 'price', label: 'Sale price' },
];

export function isAdjustAction(value: string): value is AdjustAction {
  return ADJUST_ACTION_GROUPS.some((group) =>
    group.actions.some((action) => action.value === value),
  );
}

export interface AdjustDraft {
  action: AdjustAction;
  percent: string;
  amount: string;
  price: string;
  saleMode: SaleMode;
  validUntil: string;
  keepWasPrice: boolean;
}

export type AdjustField = 'percent' | 'amount' | 'price' | null;

export function draftField(draft: Pick<AdjustDraft, 'action' | 'saleMode'>): AdjustField {
  switch (draft.action) {
    case 'lower-percent':
    case 'raise-percent':
      return 'percent';
    case 'lower-amount':
    case 'raise-amount':
      return 'amount';
    case 'set':
      return 'price';
    case 'start-sale':
      return draft.saleMode;
    default:
      return null;
  }
}

export function actionUsesCharm(action: AdjustAction): boolean {
  return action !== 'end-sale' && action !== 'revert' && action !== 'set-dates';
}

/** True when the action stamps an offer end date on the selected products. */
export function actionUsesDate(action: AdjustAction): boolean {
  return action === 'start-sale' || action === 'set-dates';
}

/** Reads "15", "12.5", "12,5", "١٥" or "15%" as a percent; anything else is null. */
export function parsePercentDraft(text: string): number | null {
  const clean = toWesternDigits(text)
    .replace(/[٫،,]/g, '.')
    .replace(/[%٪\s]/g, '');
  if (!/^(\d+(\.\d*)?|\.\d+)$/.test(clean)) return null;
  const value = Number(clean);
  return Number.isFinite(value) ? value : null;
}

export interface DraftResult {
  adjustment: PriceAdjustment | null;
  /** Why nothing can be applied yet; null when the adjustment is ready. */
  problem: string | null;
  /** True when the value is missing rather than wrong. */
  empty: boolean;
}

function ready(adjustment: PriceAdjustment): DraftResult {
  const issue = adjustmentIssue(adjustment);
  if (issue === 'date')
    return {
      adjustment: null,
      problem: 'Enter the offer end as a full date.',
      empty: false,
    };
  return { adjustment, problem: null, empty: false };
}

export function resolveAdjustDraft(
  draft: AdjustDraft,
  settings: Pick<ProjectSettings, 'currency' | 'locale'>,
): DraftResult {
  const field = draftField(draft);
  const text = field === null ? '' : draft[field].trim();
  const lowering = draft.action !== 'raise-percent';
  if (field !== null && text === '')
    return {
      adjustment: null,
      problem:
        field === 'percent'
          ? 'Enter a percent to preview the change.'
          : field === 'amount'
            ? 'Enter an amount to preview the change.'
            : draft.action === 'set'
              ? 'Enter the new price to preview the change.'
              : 'Enter the sale price to preview the change.',
      empty: true,
    };

  let percent = 0;
  let minor = 0;
  if (field === 'percent') {
    const parsed = parsePercentDraft(text);
    const limit = lowering ? 100 : MAX_RAISE_PERCENT;
    if (parsed === null || parsed <= 0 || (lowering ? parsed >= limit : parsed > limit))
      return {
        adjustment: null,
        problem: lowering
          ? 'Enter a percent above 0 and below 100.'
          : `Enter a percent above 0, up to ${MAX_RAISE_PERCENT}.`,
        empty: false,
      };
    percent = parsed;
  } else if (field !== null) {
    const parsed = parsePriceInput(text, settings.currency, settings.locale);
    if (parsed === null || !isUsableMinor(parsed))
      return {
        adjustment: null,
        problem: field === 'amount' ? 'Enter an amount above zero.' : 'Enter a price above zero.',
        empty: false,
      };
    minor = parsed;
  }

  switch (draft.action) {
    case 'lower-percent':
    case 'raise-percent':
      return ready({
        kind: 'percent',
        direction: draft.action === 'raise-percent' ? 'raise' : 'lower',
        percent,
      });
    case 'lower-amount':
    case 'raise-amount':
      return ready({
        kind: 'amount',
        direction: draft.action === 'raise-amount' ? 'raise' : 'lower',
        amount: minor,
      });
    case 'set':
      return ready({ kind: 'set', price: minor });
    case 'start-sale':
      return ready({
        kind: 'startSale',
        discount:
          draft.saleMode === 'percent'
            ? { by: 'percent', percent }
            : draft.saleMode === 'amount'
              ? { by: 'amount', amount: minor }
              : { by: 'price', price: minor },
        ...(draft.validUntil.trim() === '' ? {} : { validUntil: draft.validUntil.trim() }),
        keepWasPrice: draft.keepWasPrice,
      });
    case 'set-dates': {
      const day = draft.validUntil.trim();
      if (day === '')
        return {
          adjustment: null,
          problem: 'Pick the day the offer ends.',
          empty: true,
        };
      return ready({ kind: 'setDates', validUntil: day });
    }
    case 'end-sale':
      return ready({ kind: 'endSale' });
    case 'revert':
      return ready({ kind: 'revert' });
  }
}

/** True when a product already prints below a usable was-price. */
export function isOnSale(
  product: Product,
  settings: Pick<ProjectSettings, 'currency' | 'charmEnding'>,
): boolean {
  return (
    isUsableMinor(product.oldPrice) &&
    isUsableMinor(product.price) &&
    product.oldPrice > chargedPrice(product, settings)
  );
}

type MoneySettings = Pick<ProjectSettings, 'currency' | 'locale' | 'charmEnding'>;

export function describePrice(product: Product, settings: MoneySettings): string {
  const opts = { locale: settings.locale };
  const price = formatMoney(chargedPrice(product, settings), settings.currency, opts);
  return product.oldPrice === undefined
    ? price
    : `${price} (was ${formatMoney(product.oldPrice, settings.currency, opts)})`;
}

/** The ISO day an offer ends, or "" when it has none. */
function offerEndDay(product: Product): string {
  return product.validUntil?.trim() ?? '';
}

/** "ends 31 Oct" for a dated offer, and plain words when there is no date. */
function describeOfferEnd(product: Product, settings: MoneySettings): string {
  const day = offerEndDay(product);
  return day === '' ? 'no end date' : `ends ${formatOfferDate(day, settings.locale)}`;
}

/**
 * What the sample line shows: the money whenever the money moves, and the offer
 * end date only when the date is the one thing that moved, so a date-only
 * action reads as a date change while every price action stays about money.
 */
export function describeChange(
  product: Product,
  next: Product,
  settings: MoneySettings,
): { before: string; after: string } {
  const moneyMoved =
    chargedPrice(product, settings) !== chargedPrice(next, settings) ||
    product.oldPrice !== next.oldPrice;
  const dateMoved = offerEndDay(product) !== offerEndDay(next);
  return dateMoved && !moneyMoved
    ? {
        before: describeOfferEnd(product, settings),
        after: describeOfferEnd(next, settings),
      }
    : {
        before: describePrice(product, settings),
        after: describePrice(next, settings),
      };
}

export interface PriceSample {
  id: string;
  name: string;
  before: string;
  after: string;
}

export function priceSamples(
  plan: BulkPricingPlan,
  settings: MoneySettings,
  limit = 3,
): PriceSample[] {
  const changed = plan.outcomes.flatMap((outcome) =>
    outcome.status === 'changed' ? [outcome] : [],
  );
  // Products the charm ending carried far past the asked change lead, so the
  // short sample list shows the surprise rather than hiding it behind the limit.
  const ordered = [
    ...changed.filter((outcome) => outcome.charmOvershoot),
    ...changed.filter((outcome) => !outcome.charmOvershoot),
  ];
  return ordered.slice(0, limit).map((outcome) => ({
    id: outcome.product.id,
    name: outcome.product.name.trim() || 'Untitled product',
    ...describeChange(outcome.product, outcome.next, settings),
  }));
}

const SKIP_TEXT: Record<SkipReason, (count: number) => string> = {
  'no-price': (count) => `${plural(count, 'product has', 'products have')} no price to change.`,
  'not-positive': (count) => `${plural(count, 'price', 'prices')} would drop to zero or below.`,
  'not-lower': (count) => `${plural(count, 'sale price', 'sale prices')} would not be a reduction.`,
  'raises-price': (count) =>
    `${plural(count, 'sale price', 'sale prices')} would land above today's price.`,
  'bad-was-price': (count) =>
    `${plural(count, 'was price is', 'was prices are')} not a usable amount.`,
};

export interface PlanSummary {
  headline: string;
  skipped: string[];
  notes: string[];
  warnings: string[];
}

export function summarizePlan(
  plan: BulkPricingPlan,
  action: AdjustAction,
  products: readonly Product[],
): PlanSummary {
  const total = plan.outcomes.length;
  const changed = plan.updates.length;
  const headline =
    changed === 0
      ? total === 1
        ? 'The selected product does not change.'
        : `None of the ${total} selected products change.`
      : changed === total
        ? `Changes ${changed === 1 ? 'the selected product' : `all ${changed} selected products`}.`
        : `Changes ${changed} of ${total} selected products.`;

  const skipped: string[] = [];
  if (plan.skipped > 0) {
    for (const reason of Object.keys(SKIP_TEXT) as SkipReason[]) {
      const count = plan.skippedBy[reason] ?? 0;
      if (count > 0) skipped.push(SKIP_TEXT[reason](count));
    }
  }

  const notes: string[] = [];
  if (plan.unchanged > 0) {
    notes.push(
      action === 'end-sale' || action === 'revert'
        ? `${plural(plan.unchanged, 'product is', 'products are')} not on sale.`
        : action === 'set-dates'
          ? `${plural(plan.unchanged, 'product already ends', 'products already end')} on that date.`
          : `${plural(plan.unchanged, 'product stays', 'products stay')} at the same price.`,
    );
  }
  if (plan.charmHeld > 0)
    notes.push(
      `The charm ending rounds ${plan.charmHeld === 1 ? 'it' : 'them'} back to the same printed price.`,
    );
  if (action !== 'set-dates' && products.some((product) => product.multiBuy !== undefined))
    notes.push('Multi-buy deals are not changed.');

  const warnings: string[] = [];
  if (plan.atOrAboveWasPrice > 0)
    warnings.push(
      `${plural(plan.atOrAboveWasPrice, 'product', 'products')} would cost at least ${plan.atOrAboveWasPrice === 1 ? 'its' : 'their'} was price.`,
    );
  if (plan.charmOvershoot > 0)
    warnings.push(
      `${plural(plan.charmOvershoot, 'price moves', 'prices move')} more than twice as far as asked, to reach the charm ending.`,
    );
  return { headline, skipped, notes, warnings };
}

export function adjustNotice(
  action: AdjustAction,
  plan: Pick<BulkPricingPlan, 'updates' | 'skipped'>,
): string {
  const changed = plan.updates.length;
  const base =
    action === 'start-sale'
      ? `Started a sale on ${plural(changed, 'product', 'products')}.`
      : action === 'set-dates'
        ? `Set the offer end date on ${plural(changed, 'product', 'products')}.`
        : action === 'end-sale'
          ? `Ended the sale on ${plural(changed, 'product', 'products')}.`
          : action === 'revert'
            ? `Restored ${plural(changed, 'was price', 'was prices')}.`
            : `Changed ${plural(changed, 'price', 'prices')}.`;
  return plan.skipped > 0 ? `${base} Skipped ${plan.skipped}.` : base;
}

export function charmLabel(ending: ProjectSettings['charmEnding']): string {
  if (ending === 'none') return 'Round to a charm ending';
  if (ending === '0.00') return 'Round to whole amounts';
  return `Round to ${ending.slice(1)} endings`;
}

export function pastDateWarning(validUntil: string, today: string): string | null {
  const day = validUntil.trim();
  return day !== '' && day < today ? 'That end date has already passed.' : null;
}
