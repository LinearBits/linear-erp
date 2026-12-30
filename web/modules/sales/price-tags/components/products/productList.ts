import { formatCount } from '@erp/kit/format';
import type {
  CurrencyCode,
  LabelNodeShape,
  Minor,
  Product,
  ProjectSettings,
  UnitOfMeasure,
} from '../../lib/types';
import {
  CURRENCIES,
  chargedPrice,
  decimalSeparatorFor,
  discountPercent,
  formatMultiBuy,
  MIN_DEAL_QTY,
  parsePriceInput,
  splitNumberInput,
} from '../../lib/pricing';
import { isValidBarcode, suggestSymbology, SYMBOLOGY_OPTIONS } from '../../lib/barcode';
import { copiesFor } from '../../lib/sheetItems';
import { clampPrintCopies } from '../../lib/sheetMath';
import { isIsoDay, isPastIsoDay } from '../../lib/dates';
import { duplicateName } from '../../lib/names';
import { normalizeArabicLetters } from '../../lib/photoMatch';

export { isoDay } from '../../lib/dates';

export type ProductSort = 'manual' | 'name' | 'price-asc' | 'price-desc' | 'discount';

export const PRODUCT_SORTS: ReadonlyArray<{ id: ProductSort; label: string }> = [
  { id: 'manual', label: 'List order' },
  { id: 'name', label: 'Name A–Z' },
  { id: 'price-asc', label: 'Price: low to high' },
  { id: 'price-desc', label: 'Price: high to low' },
  { id: 'discount', label: 'Biggest discount' },
];

export function isProductSort(value: unknown): value is ProductSort {
  return PRODUCT_SORTS.some((sort) => sort.id === value);
}

/** How the product list lays its products out: rows, cards, or dense lines. */
export type ProductViewMode = 'list' | 'grid' | 'compact';

export function isProductViewMode(value: unknown): value is ProductViewMode {
  return value === 'list' || value === 'grid' || value === 'compact';
}

export const UNIT_OPTIONS: readonly UnitOfMeasure[] = ['kg', 'g', 'l', 'ml', 'pc', 'pack', 'm'];

/** The unit a unit select picked; its blank "None" option clears it. */
export function unitFromSelect(value: string): UnitOfMeasure | undefined {
  return UNIT_OPTIONS.find((unit) => unit === value);
}

/** Case, Arabic spelling and digit script do not matter, as in the gallery. */
function searchText(value: string): string {
  return normalizeArabicLetters(value).toLocaleLowerCase();
}

export function productMatches(product: Product, query: string): boolean {
  const needle = searchText(query.trim());
  if (needle === '') return true;
  const fields = [
    product.name,
    product.nameAr,
    product.sku,
    product.barcode,
    product.category,
    product.brand,
  ]
    .filter((value): value is string => Boolean(value))
    .map(searchText);
  return needle.split(/\s+/).every((word) => {
    if (word === 'missing:sku') return !product.sku?.trim();
    if (word === 'missing:barcode') return !product.barcode?.trim();
    if (word === 'missing:translation') return !product.nameAr?.trim();
    if (word.startsWith('sku:') && word.length > 4)
      return searchText(product.sku?.trim() ?? '') === word.slice(4);
    return fields.some((field) => field.includes(word));
  });
}

/**
 * What a product search lists: its matches, plus the product whose form is
 * open, so the form doesn't vanish mid-edit. That row is listed but isn't a
 * match: the count, "Select all shown" and "No matches" leave it out.
 */
export function searchListing<T extends Product>(
  products: readonly T[],
  query: string,
  openId: string | null,
): { listed: T[]; matchIds: Set<string> } {
  const matchIds = new Set(
    products.filter((product) => productMatches(product, query)).map((product) => product.id),
  );
  return {
    listed: products.filter((product) => product.id === openId || matchIds.has(product.id)),
    matchIds,
  };
}

/** A new product starts like this, whichever command adds it. */
export function newProduct(): Omit<Product, 'id'> {
  return { name: 'New product', price: 0 };
}

/** A copy's fields, named like design copies: "… copy", "… copy 2". */
export function productCopy(
  product: Product,
  products: Readonly<Record<string, Product>>,
): Omit<Product, 'id'> {
  const { id: _id, ...rest } = product;
  const names = Object.values(products).map((candidate) => candidate.name);
  return {
    ...rest,
    name: duplicateName(product.name.trim() || 'Untitled product', names),
  };
}

/** The settings that turn a product's stored price into the charged one. */
export type PricingSettings = Pick<ProjectSettings, 'charmEnding' | 'currency'>;

const PLAIN_PRICING: PricingSettings = { charmEnding: 'none', currency: 'EGP' };

function productDiscount(product: Product, pricing: PricingSettings): number {
  if (product.oldPrice === undefined) return -1;
  return discountPercent(product.oldPrice, chargedPrice(product, pricing)) ?? -1;
}

/** Stable: ties keep list order, so a re-sort never shuffles equal rows. */
export function sortProducts(
  products: readonly Product[],
  sort: ProductSort,
  locale?: string,
  pricing: PricingSettings = PLAIN_PRICING,
): Product[] {
  if (sort === 'manual') return [...products];
  const collator = new Intl.Collator(locale, {
    numeric: true,
    sensitivity: 'base',
  });
  const indexed = products.map((product, index) => ({ product, index }));
  const byName = (a: Product, b: Product) => collator.compare(a.name, b.name);
  indexed.sort((a, b) => {
    let result = 0;
    if (sort === 'name') result = byName(a.product, b.product);
    if (sort === 'price-asc') result = a.product.price - b.product.price;
    if (sort === 'price-desc') result = b.product.price - a.product.price;
    if (sort === 'discount')
      result = productDiscount(b.product, pricing) - productDiscount(a.product, pricing);
    return result !== 0 ? result : a.index - b.index;
  });
  return indexed.map((entry) => entry.product);
}

/** What a product row or card shows beside the name. */
export interface ProductFigures {
  /** The price that prints, after the charm ending. */
  charged: Minor;
  discount: number | null;
  deal: string | null;
  /** Labels on the canvas bound to the product. */
  tags: number;
}

export function productFigures(
  product: Product,
  settings: Pick<ProjectSettings, 'charmEnding' | 'currency' | 'locale'>,
  tagCounts: ReadonlyMap<string, number>,
): ProductFigures {
  const charged = chargedPrice(product, settings);
  return {
    charged,
    discount: product.oldPrice !== undefined ? discountPercent(product.oldPrice, charged) : null,
    deal: formatMultiBuy(product, settings),
    tags: tagCounts.get(product.id) ?? 0,
  };
}

export function tagCountsByProduct(nodes: readonly LabelNodeShape[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const node of nodes) {
    const id = node.data.productId;
    if (id) counts.set(id, (counts.get(id) ?? 0) + 1);
  }
  return counts;
}

/** Tags generated earlier from the base design, the ones a replace removes. */
export function generatedTagCount(nodes: readonly LabelNodeShape[], baseNodeId: string): number {
  return nodes.filter((node) => node.data.generatedFrom === baseNodeId).length;
}

export function nextRowIndex(current: number, key: string, count: number): number | null {
  if (count === 0) return null;
  if (key === 'ArrowDown') return Math.min(count - 1, current + 1);
  if (key === 'ArrowUp') return Math.max(0, current - 1);
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return null;
}

export function toggleInSet(selected: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(selected);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}

/** Shift-click selects every row between the anchor and the target. */
export function selectRange(
  orderedIds: readonly string[],
  anchorId: string | null,
  targetId: string,
  selected: ReadonlySet<string>,
): Set<string> {
  const next = new Set(selected);
  const from = anchorId === null ? -1 : orderedIds.indexOf(anchorId);
  const to = orderedIds.indexOf(targetId);
  if (to < 0) return next;
  if (from < 0) {
    next.add(targetId);
    return next;
  }
  const [start, end] = from < to ? [from, to] : [to, from];
  for (let index = start; index <= end; index += 1) next.add(orderedIds[index]!);
  return next;
}

/**
 * The row that takes focus once the removed rows are gone: the first one left
 * at or after the focused position, else the nearest one before it.
 */
export function focusAfterRemoval(
  orderedIds: readonly string[],
  index: number,
  removed: ReadonlySet<string>,
): string | null {
  const start = Math.max(0, Math.min(index, orderedIds.length));
  const after = orderedIds.slice(start).find((id) => !removed.has(id));
  if (after !== undefined) return after;
  const before = orderedIds
    .slice(0, start)
    .reverse()
    .find((id) => !removed.has(id));
  return before ?? null;
}

export function resultSummary(shown: number, total: number): string {
  const noun = total === 1 ? 'product' : 'products';
  return shown === total
    ? `${formatCount(total)} ${noun}`
    : `${formatCount(shown)} of ${formatCount(total)} ${noun}`;
}

/** The line under a list that shows only its first rows. */
export function moreRowsNote(hidden: number, query: string): string {
  const reach = query.trim() ? 'refine your search' : 'search or sort to reach them';
  return `+${formatCount(hidden)} more — ${reach}`;
}

export function productInitials(name: string): string {
  const words = name
    .trim()
    .split(/\s+/)
    .filter((word) => /[\p{L}\p{N}]/u.test(word));
  if (words.length === 0) return '?';
  const letters =
    words.length === 1 ? [...words[0]!].slice(0, 2) : [[...words[0]!][0], [...words[1]!][0]];
  return letters.join('').toUpperCase();
}

export interface ProductIssues {
  name?: string | undefined;
  price?: string | undefined;
  oldPrice?: string | undefined;
  barcode?: string | undefined;
  validUntil?: string | undefined;
}

/** Advisory messages for the inline editor; none of them block saving. */
export function productIssues(
  product: Product,
  today: string,
  pricing: PricingSettings,
): ProductIssues {
  const issues: ProductIssues = {};
  if (product.name.trim() === '') {
    issues.name = 'Add a name — it prints on every tag.';
  }
  // The same test as the preflight "Prices are above zero" check.
  if (!(product.price > 0 && chargedPrice(product, pricing) > 0)) {
    issues.price = 'Enter a price above zero.';
  }
  if (product.oldPrice !== undefined && product.oldPrice <= chargedPrice(product, pricing)) {
    issues.oldPrice = 'Should be higher than the price to show a saving.';
  }
  const barcode = product.barcode?.trim();
  if (barcode) {
    const symbology = suggestSymbology(barcode);
    if (!isValidBarcode(barcode, symbology)) {
      const name = SYMBOLOGY_OPTIONS.find((option) => option.id === symbology)?.name ?? symbology;
      issues.barcode = `Won’t scan as ${name} — check the digits.`;
    }
  }
  const from = isIsoDay(product.validFrom) ? product.validFrom : undefined;
  const until = isIsoDay(product.validUntil) ? product.validUntil : undefined;
  if (isPastIsoDay(product.validUntil, today)) {
    issues.validUntil = 'This offer has already ended.';
  } else if (from !== undefined && until !== undefined && until < from) {
    issues.validUntil = 'Ends before the offer starts.';
  }
  return issues;
}

/**
 * A price as its field shows it: no grouping and the locale's decimal mark,
 * so "5,000" for KD 5 in a German project parses back to the same amount.
 */
export function priceDraft(
  minor: Minor | undefined,
  currency: CurrencyCode,
  locale: string,
): string {
  if (minor === undefined) return '';
  const units = CURRENCIES[currency].minorUnits;
  return (minor / 10 ** units).toFixed(units).replace('.', decimalSeparatorFor(locale));
}

/**
 * What a price field should commit: a new amount, a cleared optional amount,
 * or null when the draft is invalid or unchanged. Enter and blur both commit,
 * so skipping unchanged values keeps no-op steps out of undo history.
 */
export function resolvePriceCommit(
  draft: string,
  current: Minor | undefined,
  options: { currency: CurrencyCode; locale: string; required?: boolean | undefined },
): { minor: Minor | undefined } | null {
  if (draft.trim() === priceDraft(current, options.currency, options.locale)) {
    return null;
  }
  if (draft.trim() === '') {
    return options.required || current === undefined ? null : { minor: undefined };
  }
  const parsed = parsePriceInput(draft, options.currency, options.locale);
  return parsed === null || parsed === current ? null : { minor: parsed };
}

/** Why a price field's text can't be saved, or null when it can. */
export function priceDraftError(
  draft: string,
  options: { currency: CurrencyCode; locale: string; required?: boolean | undefined },
): string | null {
  if (draft.trim() === '') {
    return options.required ? 'Price is required.' : null;
  }
  if (parsePriceInput(draft, options.currency, options.locale) !== null) {
    return null;
  }
  return splitNumberInput(draft, options.locale)?.negative
    ? 'Prices can’t be negative.'
    : `Enter an amount like 19${decimalSeparatorFor(options.locale)}99.`;
}

/** Any amount above zero, half a kilo included; anything else clears it. */
export function resolvePackQty(draft: string): number | undefined {
  const value = Number.parseFloat(draft);
  return Number.isFinite(value) && value > 0 ? value : undefined;
}

/** Text that is empty or unreadable keeps the previous quantity, so a field
 * cleared for retyping does not snap back to the minimum mid-edit. */
export function resolveDealQty(draft: string, previous: number): number {
  const next = Number(draft);
  if (draft.trim() === '' || !Number.isFinite(next)) return previous;
  return Math.max(MIN_DEAL_QTY, Math.round(next));
}

/** Blank text returns to the sheet default; unreadable text keeps the count. */
export function resolveCopiesDraft(
  draft: string,
  previous: number | undefined,
): number | undefined {
  if (draft.trim() === '') return undefined;
  const next = Number(draft);
  return Number.isFinite(next) ? clampPrintCopies(Math.round(next)) : previous;
}

/** One step from the count the product prints now, its own or the default. */
export function stepCopies(
  copies: number | undefined,
  copiesPerProduct: number,
  direction: 1 | -1,
): number {
  return clampPrintCopies(copiesFor({ copies }, copiesPerProduct) + direction);
}

export function copiesKeyStep(key: string): 1 | -1 | null {
  if (key === '+' || key === '=') return 1;
  if (key === '-' || key === '_') return -1;
  return null;
}

/** Tags the listed products put on a print sheet. */
export function printTagCount(
  products: Readonly<Record<string, Product>>,
  productIds: readonly string[],
  copiesPerProduct: number,
): number {
  return productIds.reduce((total, id) => total + copiesFor(products[id], copiesPerProduct), 0);
}
