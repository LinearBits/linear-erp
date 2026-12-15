import type { LabelElement, Product, ProjectSettings, ShowWhen, ShowWhenField } from '../types';
import { chargedPrice, isMarkedDown, unitPrice } from './pricing';

export type ShowWhenKind = ShowWhen['when'];

export interface ShowWhenFieldOption {
  id: ShowWhenField;
  label: string;
  /** Lower-case form for the "Has …" and "No …" badges. */
  short: string;
  /** Noun phrase for sentences: "has a was price". */
  phrase: string;
}

export const SHOW_WHEN_FIELDS: readonly ShowWhenFieldOption[] = [
  {
    id: 'oldPrice',
    label: 'Was price',
    short: 'was price',
    phrase: 'a was price',
  },
  {
    id: 'multiBuy',
    label: 'Multi-buy deal',
    short: 'multi-buy',
    phrase: 'a multi-buy deal',
  },
  {
    id: 'validFrom',
    label: 'Offer start date',
    short: 'start date',
    phrase: 'an offer start date',
  },
  {
    id: 'validUntil',
    label: 'Offer end date',
    short: 'end date',
    phrase: 'an offer end date',
  },
  { id: 'note', label: 'Note', short: 'note', phrase: 'a note' },
  {
    id: 'nameAr',
    label: 'Arabic name',
    short: 'Arabic name',
    phrase: 'an Arabic name',
  },
  { id: 'brand', label: 'Brand', short: 'brand', phrase: 'a brand' },
  {
    id: 'origin',
    label: 'Country of origin',
    short: 'origin',
    phrase: 'a country of origin',
  },
  { id: 'sizes', label: 'Sizes', short: 'sizes', phrase: 'sizes' },
  {
    id: 'imageSrc',
    label: 'Product photo',
    short: 'photo',
    phrase: 'a product photo',
  },
  { id: 'barcode', label: 'Barcode', short: 'barcode', phrase: 'a barcode' },
  { id: 'sku', label: 'SKU', short: 'SKU', phrase: 'an SKU' },
  {
    id: 'category',
    label: 'Category',
    short: 'category',
    phrase: 'a category',
  },
  {
    id: 'unitPrice',
    label: 'Unit price',
    short: 'unit price',
    phrase: 'a unit price',
  },
];

const FIELD_BY_ID = new Map(SHOW_WHEN_FIELDS.map((field) => [field.id, field]));

const KINDS: Record<ShowWhenKind, true> = {
  onSale: true,
  has: true,
  lacks: true,
};

function isKind(value: unknown): value is ShowWhenKind {
  return typeof value === 'string' && Object.hasOwn(KINDS, value);
}

export function isShowWhenField(value: unknown): value is ShowWhenField {
  return typeof value === 'string' && FIELD_BY_ID.has(value as ShowWhenField);
}

/** A clean copy of a stored rule, or null when it cannot be evaluated. */
export function normalizeShowWhen(value: unknown): ShowWhen | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  const { when, field } = value as Record<string, unknown>;
  if (!isKind(when)) return null;
  if (when === 'onSale') return { when };
  return isShowWhenField(field) ? { when, field } : null;
}

export function sameShowWhen(
  a: ShowWhen | null | undefined,
  b: ShowWhen | null | undefined,
): boolean {
  return a?.when === b?.when && a?.field === b?.field;
}

export function productOnSale(
  product: Product,
  settings: Pick<ProjectSettings, 'charmEnding' | 'currency'>,
): boolean {
  return (
    product.oldPrice !== undefined &&
    isMarkedDown(product.oldPrice, chargedPrice(product, settings))
  );
}

const filled = (value: string | undefined): boolean =>
  typeof value === 'string' && value.trim() !== '';

export function productHasField(
  product: Product,
  field: ShowWhenField,
  settings: ProjectSettings,
): boolean {
  switch (field) {
    case 'oldPrice':
      return Number.isFinite(product.oldPrice);
    case 'multiBuy':
      return Boolean(product.multiBuy);
    case 'sizes':
      return (product.sizes ?? []).some((size) => filled(size));
    case 'unitPrice':
      return (
        settings.showUnitPrice &&
        unitPrice(
          { ...product, price: chargedPrice(product, settings) },
          settings.unitPriceBasis,
        ) !== null
      );
    default:
      return filled(product[field]);
  }
}

/**
 * Whether a rule lets the element print. Unbound designs and template previews
 * have no real product to test, so they show every element.
 */
export function showWhenHolds(
  rule: ShowWhen | undefined,
  product: Product | null,
  settings: ProjectSettings,
  preview = false,
): boolean {
  if (!rule || !product || preview) return true;
  switch (rule.when) {
    case 'onSale':
      return productOnSale(product, settings);
    case 'has':
      return rule.field ? productHasField(product, rule.field, settings) : true;
    case 'lacks':
      return rule.field ? !productHasField(product, rule.field, settings) : true;
    default:
      return true;
  }
}

/** A visible element that its rule removes for this product. */
export function isRuleHidden(
  element: LabelElement,
  product: Product | null,
  settings: ProjectSettings,
  preview = false,
): boolean {
  return !element.hidden && !showWhenHolds(element.showWhen, product, settings, preview);
}

/** Short badge text: "On sale", "Has was price", "No barcode". */
export function showWhenLabel(rule: ShowWhen): string {
  if (rule.when === 'onSale') return 'On sale';
  const field = rule.field ? FIELD_BY_ID.get(rule.field) : undefined;
  if (!field) return 'Always';
  return `${rule.when === 'has' ? 'Has' : 'No'} ${field.short}`;
}

/** Sentence for tooltips and screen readers. */
export function showWhenDescription(rule: ShowWhen): string {
  if (rule.when === 'onSale')
    return 'Shown only when the product is on sale (its was price is above the price).';
  const field = rule.field ? FIELD_BY_ID.get(rule.field) : undefined;
  if (!field) return 'Always shown.';
  return rule.when === 'has'
    ? `Shown only when the product has ${field.phrase}.`
    : `Shown only when the product has no ${field.short}.`;
}
