import type { Minor, Product, ProjectSettings } from '../types';
import { applyCharmEnding, chargedPrice, CURRENCIES } from './pricing';

export type PriceDirection = 'raise' | 'lower';

type SaleDiscount =
  | { by: 'percent'; percent: number }
  | { by: 'amount'; amount: Minor }
  | { by: 'price'; price: Minor };

export type PriceAdjustment =
  | { kind: 'percent'; direction: PriceDirection; percent: number }
  | { kind: 'amount'; direction: PriceDirection; amount: Minor }
  | { kind: 'set'; price: Minor }
  | {
      kind: 'startSale';
      discount: SaleDiscount;
      /** ISO day the offer ends; unset keeps each product's current date. */
      validUntil?: string | undefined;
      /** Discounts from an existing was-price instead of stacking on the sale price. */
      keepWasPrice?: boolean | undefined;
    }
  | { kind: 'endSale' }
  | { kind: 'revert' }
  /** Stamps one offer end date without touching any price. */
  | { kind: 'setDates'; validUntil: string };

export type AdjustmentIssue = 'percent' | 'amount' | 'price' | 'date';

export type SkipReason =
  /** The product has no usable price to change. */
  | 'no-price'
  /** The new price would be zero or negative. */
  | 'not-positive'
  /** The sale price would not be below the was-price. */
  | 'not-lower'
  /** The sale price would be above what the product charges today. */
  | 'raises-price'
  /** The stored was-price is not a usable amount. */
  | 'bad-was-price';

export type PriceOutcome =
  | {
      status: 'changed';
      product: Product;
      next: Product;
      /** The charm ending carried the price more than twice as far as asked. */
      charmOvershoot: boolean;
    }
  | {
      status: 'unchanged';
      product: Product;
      /** The new price printed the same, so the stored price was left alone. */
      charmHeld?: boolean | undefined;
    }
  | { status: 'skipped'; product: Product; reason: SkipReason };

export interface BulkPricingOptions {
  settings: Pick<ProjectSettings, 'currency' | 'charmEnding'>;
  /** Writes the project's charm ending into every new price. */
  charm?: boolean | undefined;
}

export interface BulkPricingPlan {
  outcomes: PriceOutcome[];
  /** The products that change, already adjusted, in input order. */
  updates: Product[];
  unchanged: number;
  /** Unchanged products the charm ending rounded back to the same printed price. */
  charmHeld: number;
  skipped: number;
  skippedBy: Partial<Record<SkipReason, number>>;
  /** Changed products whose printed price is not below their was-price. */
  atOrAboveWasPrice: number;
  /** Changed products the charm ending moved much further than asked. */
  charmOvershoot: number;
}

export const MAX_RAISE_PERCENT = 1000;

const BASIS_POINTS = 10_000;

export function isUsableMinor(value: unknown): value is Minor {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
}

export function isIsoDay(value: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) return false;
  const [year, month, day] = match.slice(1).map(Number);
  const date = new Date(Date.UTC(year!, month! - 1, day));
  return (
    date.getUTCFullYear() === year && date.getUTCMonth() === month! - 1 && date.getUTCDate() === day
  );
}

function percentIssue(percent: number, direction: PriceDirection): boolean {
  if (!Number.isFinite(percent) || percent <= 0) return true;
  return direction === 'lower' ? percent >= 100 : percent > MAX_RAISE_PERCENT;
}

export function adjustmentIssue(adjustment: PriceAdjustment): AdjustmentIssue | null {
  switch (adjustment.kind) {
    case 'percent':
      return percentIssue(adjustment.percent, adjustment.direction) ? 'percent' : null;
    case 'amount':
      return isUsableMinor(adjustment.amount) ? null : 'amount';
    case 'set':
      return isUsableMinor(adjustment.price) ? null : 'price';
    case 'startSale': {
      const { discount, validUntil } = adjustment;
      if (discount.by === 'percent' && percentIssue(discount.percent, 'lower')) return 'percent';
      if (discount.by === 'amount' && !isUsableMinor(discount.amount)) return 'amount';
      if (discount.by === 'price' && !isUsableMinor(discount.price)) return 'price';
      if (validUntil !== undefined && !isIsoDay(validUntil)) return 'date';
      return null;
    }
    case 'setDates':
      return isIsoDay(adjustment.validUntil) ? null : 'date';
    default:
      return null;
  }
}

/** Integer percent change on minor units, rounding half up to the nearest minor unit. */
export function scaleByPercent(price: Minor, percent: number, direction: PriceDirection): Minor {
  const basisPoints = Math.round(percent * 100);
  const factor = direction === 'lower' ? BASIS_POINTS - basisPoints : BASIS_POINTS + basisPoints;
  return Math.floor((price * factor + BASIS_POINTS / 2) / BASIS_POINTS);
}

/**
 * Applies the charm ending in a direction: "down" never lands above the raw
 * price (a discount is never smaller than asked), "up" never below it, and
 * "same" keeps the whole units exactly as a printed tag does.
 */
export function charmRound(
  minor: Minor,
  settings: BulkPricingOptions['settings'],
  mode: 'down' | 'up' | 'same',
): Minor {
  if (settings.charmEnding === 'none') return minor;
  const rounded = applyCharmEnding(minor, settings.charmEnding, settings.currency);
  const scale = 10 ** CURRENCIES[settings.currency].minorUnits;
  if (mode === 'down' && rounded > minor) return rounded - scale;
  if (mode === 'up' && rounded < minor) return rounded + scale;
  return rounded;
}

function withoutSale(product: Product): Product {
  const { oldPrice: _oldPrice, validUntil: _validUntil, ...rest } = product;
  return rest;
}

/**
 * True when the charm ending carried the new price more than twice as far as
 * the adjustment asked — a 10% cut that lands as 50% off, say — so the preview
 * can say so instead of quietly over-discounting a cheap product.
 */
function overshotCharm(base: Minor, raw: Minor, price: Minor): boolean {
  return Math.abs(price - raw) > Math.abs(raw - base);
}

/**
 * The same deal as far as a tag is concerned. The charm ending decides the
 * printed price, so a new stored price that still prints the same number is no
 * change at all: writing it would move the entered amount — sometimes upwards
 * under "lower by" — for a tag nobody could tell apart.
 */
function sameDeal(a: Product, b: Product, settings: BulkPricingOptions['settings']): boolean {
  return (
    chargedPrice(a, settings) === chargedPrice(b, settings) &&
    a.oldPrice === b.oldPrice &&
    a.validUntil === b.validUntil
  );
}

export function adjustProductPrice(
  product: Product,
  adjustment: PriceAdjustment,
  options: BulkPricingOptions,
): PriceOutcome {
  if (adjustmentIssue(adjustment) !== null) return { status: 'unchanged', product };

  const { settings } = options;
  const charm = (minor: Minor, mode: 'down' | 'up' | 'same') =>
    options.charm ? charmRound(minor, settings, mode) : minor;
  // The tag prints the charm-rounded price even when the new price is not
  // rounded, so the guards must look at that printed value.
  const printsPositive = (minor: Minor) =>
    minor > 0 && chargedPrice({ price: minor }, settings) > 0;
  const skip = (reason: SkipReason): PriceOutcome => ({
    status: 'skipped',
    product,
    reason,
  });
  const result = (next: Product, charmOvershoot = false): PriceOutcome =>
    sameDeal(product, next, settings)
      ? {
          status: 'unchanged',
          product,
          ...(next.price === product.price ? {} : { charmHeld: true }),
        }
      : { status: 'changed', product, next, charmOvershoot };

  switch (adjustment.kind) {
    case 'setDates':
      return result({ ...product, validUntil: adjustment.validUntil });

    case 'endSale':
      if (product.oldPrice === undefined && product.validUntil === undefined)
        return { status: 'unchanged', product };
      return result(withoutSale(product));

    case 'revert':
      if (product.oldPrice === undefined) return { status: 'unchanged', product };
      if (!isUsableMinor(product.oldPrice)) return skip('bad-was-price');
      return result({ ...withoutSale(product), price: product.oldPrice });

    case 'set': {
      const price = charm(adjustment.price, 'same');
      if (!printsPositive(price)) return skip('not-positive');
      return result({ ...product, price });
    }

    default:
      break;
  }

  if (!isUsableMinor(product.price)) return skip('no-price');
  const current = chargedPrice(product, settings);

  if (adjustment.kind === 'percent' || adjustment.kind === 'amount') {
    const { direction } = adjustment;
    const raw =
      adjustment.kind === 'percent'
        ? scaleByPercent(current, adjustment.percent, direction)
        : direction === 'lower'
          ? current - adjustment.amount
          : current + adjustment.amount;
    const price = raw > 0 ? charm(raw, direction === 'lower' ? 'down' : 'up') : raw;
    if (!printsPositive(price)) return skip('not-positive');
    return result({ ...product, price }, overshotCharm(current, raw, price));
  }

  if (adjustment.kind !== 'startSale') return { status: 'unchanged', product };

  const continuing =
    adjustment.keepWasPrice === true &&
    isUsableMinor(product.oldPrice) &&
    product.oldPrice > current;
  const was = continuing ? (product.oldPrice as Minor) : current;
  const { discount } = adjustment;
  const raw =
    discount.by === 'percent'
      ? scaleByPercent(was, discount.percent, 'lower')
      : discount.by === 'amount'
        ? was - discount.amount
        : discount.price;
  const price = raw > 0 ? charm(raw, 'down') : raw;
  if (!printsPositive(price)) return skip('not-positive');
  const printed = chargedPrice({ price }, settings);
  if (printed >= was) return skip('not-lower');
  // Discounting from a was-price that is far above today's price can land above
  // today's price: a sale must never raise what the tag prints.
  if (printed > current) return skip('raises-price');
  return result(
    {
      ...product,
      price,
      oldPrice: was,
      ...(adjustment.validUntil === undefined ? {} : { validUntil: adjustment.validUntil }),
    },
    overshotCharm(was, raw, price),
  );
}

export function planBulkPricing(
  products: readonly Product[],
  adjustment: PriceAdjustment,
  options: BulkPricingOptions,
): BulkPricingPlan {
  const plan: BulkPricingPlan = {
    outcomes: [],
    updates: [],
    unchanged: 0,
    charmHeld: 0,
    skipped: 0,
    skippedBy: {},
    atOrAboveWasPrice: 0,
    charmOvershoot: 0,
  };
  for (const product of products) {
    const outcome = adjustProductPrice(product, adjustment, options);
    plan.outcomes.push(outcome);
    if (outcome.status === 'changed') {
      plan.updates.push(outcome.next);
      if (outcome.charmOvershoot) plan.charmOvershoot += 1;
      const { oldPrice } = outcome.next;
      if (oldPrice !== undefined && chargedPrice(outcome.next, options.settings) >= oldPrice)
        plan.atOrAboveWasPrice += 1;
    } else if (outcome.status === 'skipped') {
      plan.skipped += 1;
      plan.skippedBy[outcome.reason] = (plan.skippedBy[outcome.reason] ?? 0) + 1;
    } else {
      plan.unchanged += 1;
      if (outcome.charmHeld === true) plan.charmHeld += 1;
    }
  }
  return plan;
}
