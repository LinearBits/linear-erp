import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatPercent } from '@erp/kit/format';

/**
 * A promotion's rule and targeting (linear-erp `PromotionTiersEditor`,
 * `PromotionEntityMultiSelect`), checked the way the promotions service
 * checks them (backend/erp/internal/modules/promotions/service/validation.go):
 * a percentage is above 0 and at most 100, buy X get Y needs whole quantities
 * of at least 1, a tiered discount needs at least one tier with a distinct
 * minimum spend, and a product or category scope needs at least one of them.
 */

export type PromotionType = 'percentage' | 'fixed_amount' | 'buy_x_get_y' | 'tiered_discount';
export type AppliesTo = 'all' | 'products' | 'categories';

export interface TierDraft {
  readonly key: string;
  /** Typed text, so a half-typed number stays as typed. */
  readonly minAmount: string;
  readonly percentage: string;
}

export interface RulesDraft {
  readonly type: PromotionType;
  readonly discountValue: string;
  readonly maxDiscount: string;
  readonly minOrder: string;
  readonly buyQuantity: string;
  readonly getQuantity: string;
  readonly tiers: readonly TierDraft[];
  readonly appliesTo: AppliesTo;
  readonly productIds: readonly string[];
  readonly categoryIds: readonly string[];
  readonly customerGroupIds: readonly string[];
  readonly customerSegmentIds: readonly string[];
}

const TYPES: readonly PromotionType[] = [
  'percentage',
  'fixed_amount',
  'buy_x_get_y',
  'tiered_discount',
];
const SCOPES: readonly AppliesTo[] = ['all', 'products', 'categories'];

function n(value: unknown): number | null {
  if (value === null || value === undefined || (typeof value === 'string' && !value.trim()))
    return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

function asText(value: unknown): string {
  const parsed = n(value);
  return parsed === null ? '' : String(parsed);
}

/** A JSON list stored as an array, or as its JSON text. */
function jsonList(value: unknown): unknown[] {
  if (Array.isArray(value)) return value;
  if (typeof value === 'string' && value.trim().startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(value);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  return [];
}

function idsOf(value: unknown): readonly string[] {
  const out: string[] = [];
  for (const item of jsonList(value)) {
    if (typeof item === 'string' && item.trim() && !out.includes(item.trim()))
      out.push(item.trim());
  }
  return out;
}

export function newTier(minAmount = '', percentage = ''): TierDraft {
  return { key: `t-${crypto.randomUUID()}`, minAmount, percentage };
}

/** The editor's starting point, from the stored promotion. */
export function draftFromPromotion(record: ErpRecord): RulesDraft {
  const type = String(record['promotion_type'] ?? '') as PromotionType;
  const scope = String(record['applies_to'] ?? 'all') as AppliesTo;
  const tiers = jsonList(record['tiers'])
    .filter((t): t is Record<string, unknown> => !!t && typeof t === 'object')
    .map((t) => newTier(asText(t['min_amount']), asText(t['percentage'])));
  return {
    type: TYPES.includes(type) ? type : 'percentage',
    discountValue: asText(record['discount_value']),
    maxDiscount: asText(record['max_discount_amount']),
    minOrder: asText(record['min_order_amount']),
    buyQuantity: asText(record['buy_quantity']),
    getQuantity: asText(record['get_quantity']),
    tiers,
    appliesTo: SCOPES.includes(scope) ? scope : 'all',
    productIds: idsOf(record['product_ids']),
    categoryIds: idsOf(record['category_ids']),
    customerGroupIds: idsOf(record['customer_group_ids']),
    customerSegmentIds: idsOf(record['customer_segment_ids']),
  };
}

/** Whether two drafts hold the same rule; tier keys only track rows on screen. */
export function sameRules(a: RulesDraft, b: RulesDraft): boolean {
  const comparable = (draft: RulesDraft) =>
    JSON.stringify({
      ...draft,
      tiers: draft.tiers.map((tier) => [tier.minAmount, tier.percentage]),
    });
  return comparable(a) === comparable(b);
}

/**
 * The tier "Add tier" proposes: double the highest tier's spend (100 when it
 * has none) at 5 points more off, capped at 100%; 100 and 5% for the first.
 */
export function nextTier(tiers: readonly TierDraft[]): TierDraft {
  const last = sortedTiers(tiers).at(-1);
  if (!last) return newTier('100', '5');
  const min = (n(last.minAmount) ?? 0) * 2 || 100;
  const pct = Math.min(100, (n(last.percentage) ?? 0) + 5);
  return newTier(String(min), String(pct));
}

/** Tiers by minimum spend, smallest first (the order checkout reads them in). */
export function sortedTiers(tiers: readonly TierDraft[]): readonly TierDraft[] {
  return [...tiers].sort((a, b) => (n(a.minAmount) ?? 0) - (n(b.minAmount) ?? 0));
}

export type RulesResult =
  | { readonly ok: true; readonly payload: Record<string, unknown> }
  | { readonly ok: false; readonly error: string; readonly field: string };

const fail = (field: string, error: string): RulesResult => ({ ok: false, error, field });

function optionalAmount(raw: string): number | null | 'bad' {
  if (!raw.trim()) return null;
  const value = n(raw);
  return value === null || value < 0 ? 'bad' : value;
}

/** The editor section that holds a field's input, so a failed save can open it. */
export function sectionOfField(field: string): 'discount' | 'applies-to' | null {
  if (field === 'product_ids' || field === 'category_ids') return 'applies-to';
  return field ? 'discount' : null;
}

/** Validates the draft into the promotion fields a save sends. */
export function rulesPayload(draft: RulesDraft): RulesResult {
  const payload: Record<string, unknown> = { promotion_type: draft.type };
  const minOrder = optionalAmount(draft.minOrder);
  if (minOrder === 'bad') return fail('min_order_amount', 'The minimum order must be 0 or more.');
  payload['min_order_amount'] = minOrder;
  const cap = optionalAmount(draft.maxDiscount);
  if (cap === 'bad') return fail('max_discount_amount', 'The discount cap must be 0 or more.');
  payload['max_discount_amount'] = cap;

  if (draft.type === 'percentage' || draft.type === 'fixed_amount') {
    const value = n(draft.discountValue);
    if (draft.type === 'percentage' && (value === null || value <= 0 || value > 100)) {
      return fail('discount_value', 'A percentage off is above 0 and at most 100.');
    }
    if (draft.type === 'fixed_amount' && (value === null || value <= 0)) {
      return fail('discount_value', 'An amount off is above 0.');
    }
    payload['discount_value'] = value;
  }
  if (draft.type === 'buy_x_get_y') {
    for (const [key, raw, label] of [
      ['buy_quantity', draft.buyQuantity, 'Buy'],
      ['get_quantity', draft.getQuantity, 'Get'],
    ] as const) {
      const value = n(raw);
      if (value === null || value < 1 || !Number.isInteger(value)) {
        return fail(key, `${label} quantity is a whole number of at least 1.`);
      }
      payload[key] = value;
    }
  }
  if (draft.type === 'tiered_discount') {
    if (draft.tiers.length === 0) return fail('tiers', 'Add at least one tier.');
    const seen = new Set<number>();
    const tiers: { min_amount: number; percentage: number }[] = [];
    for (const tier of sortedTiers(draft.tiers)) {
      const row = draft.tiers.indexOf(tier) + 1;
      const min = n(tier.minAmount);
      const pct = n(tier.percentage);
      if (min === null || min < 0)
        return fail('tiers', `Tier ${row} needs a minimum spend of 0 or more.`);
      if (pct === null || pct <= 0 || pct > 100) {
        return fail('tiers', `Tier ${row} needs a discount above 0% and at most 100%.`);
      }
      if (seen.has(min)) return fail('tiers', 'Two tiers start at the same spend; keep one.');
      seen.add(min);
      tiers.push({ min_amount: min, percentage: pct });
    }
    payload['tiers'] = tiers;
  }

  payload['applies_to'] = draft.appliesTo;
  if (draft.appliesTo === 'products' && draft.productIds.length === 0) {
    return fail('product_ids', 'Pick at least one product, or apply it to all products.');
  }
  if (draft.appliesTo === 'categories' && draft.categoryIds.length === 0) {
    return fail('category_ids', 'Pick at least one category, or apply it to all products.');
  }
  // Ids outside the chosen scope are cleared, so checkout never reads a stale list.
  payload['product_ids'] = draft.appliesTo === 'products' ? [...draft.productIds] : [];
  payload['category_ids'] = draft.appliesTo === 'categories' ? [...draft.categoryIds] : [];
  payload['customer_group_ids'] = [...draft.customerGroupIds];
  payload['customer_segment_ids'] = [...draft.customerSegmentIds];
  return { ok: true, payload };
}

/** The rule in words, for the preview and the hub ("Spend 500 or more: 5% off"). */
export function describeRule(
  draft: RulesDraft,
  money: (value: number) => string,
): readonly string[] {
  const lines: string[] = [];
  const value = n(draft.discountValue) ?? 0;
  if (draft.type === 'percentage') lines.push(`${formatPercent(value, 2)} off`);
  if (draft.type === 'fixed_amount') lines.push(`${money(value)} off`);
  if (draft.type === 'buy_x_get_y') {
    lines.push(`Buy ${n(draft.buyQuantity) ?? '?'}, get ${n(draft.getQuantity) ?? '?'} free`);
  }
  if (draft.type === 'tiered_discount') {
    for (const tier of sortedTiers(draft.tiers)) {
      lines.push(
        `Spend ${money(n(tier.minAmount) ?? 0)} or more: ${formatPercent(n(tier.percentage) ?? 0, 2)} off`,
      );
    }
  }
  const cap = n(draft.maxDiscount);
  if (cap && cap > 0) lines.push(`Never more than ${money(cap)} off an order`);
  const min = n(draft.minOrder);
  if (min && min > 0) lines.push(`On orders of ${money(min)} or more`);
  lines.push(
    draft.appliesTo === 'products'
      ? `On ${countOf(draft.productIds.length, 'chosen product')}`
      : draft.appliesTo === 'categories'
        ? `On ${countOf(draft.categoryIds.length, 'chosen category', 'chosen categories')}`
        : 'On every product',
  );
  if (draft.customerGroupIds.length > 0) {
    lines.push(`For ${countOf(draft.customerGroupIds.length, 'customer group')} only`);
  }
  if (draft.customerSegmentIds.length > 0) {
    lines.push(`For customers in ${countOf(draft.customerSegmentIds.length, 'segment')} only`);
  }
  return lines;
}

/** The discount a basket of `spend` gets under the draft's tiers (0 below the first). */
export function tierFor(draft: RulesDraft, spend: number): number {
  let pct = 0;
  for (const tier of sortedTiers(draft.tiers)) {
    const min = n(tier.minAmount);
    if (min !== null && spend >= min) pct = n(tier.percentage) ?? 0;
  }
  return pct;
}

/** What a basket of `spend` gets under the draft's tiers, after its minimum order and cap. */
export function tierDiscount(
  draft: RulesDraft,
  spend: number,
): {
  readonly pct: number;
  readonly amount: number;
  readonly capped: boolean;
  readonly belowMinimum: boolean;
} {
  if (spend < (n(draft.minOrder) ?? 0)) {
    return { pct: 0, amount: 0, capped: false, belowMinimum: true };
  }
  const pct = tierFor(draft, spend);
  const full = (spend * pct) / 100;
  const cap = n(draft.maxDiscount) ?? 0;
  const capped = cap > 0 && full > cap;
  return { pct, amount: capped ? cap : full, capped, belowMinimum: false };
}

/** A single eligible line for buy X get Y, or the sum of eligible lines for other rules. */
export function previewDiscount(
  draft: RulesDraft,
  basket: number,
  eligible: number,
  units: number,
) {
  const belowMinimum = basket < (n(draft.minOrder) ?? 0);
  const buy = n(draft.buyQuantity) ?? 0;
  const get = n(draft.getQuantity) ?? 0;
  const freeUnits =
    draft.type === 'buy_x_get_y' && !belowMinimum && buy > 0 && get > 0
      ? Math.floor(units / (buy + get)) * get
      : 0;
  const value = n(draft.discountValue) ?? 0;
  const pct = draft.type === 'tiered_discount' ? tierFor(draft, eligible) : value;
  const discount = belowMinimum
    ? 0
    : draft.type === 'buy_x_get_y'
      ? units > 0
        ? (eligible * freeUnits) / units
        : 0
      : draft.type === 'fixed_amount'
        ? value
        : (eligible * pct) / 100;
  const cap = n(draft.maxDiscount) ?? 0;
  const amount = Math.min(discount, eligible, cap > 0 ? cap : Infinity);
  return { amount, belowMinimum, freeUnits, capped: amount < discount };
}
