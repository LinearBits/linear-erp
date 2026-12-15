import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';

/**
 * The variant generator's maths: the options picked for each attribute,
 * every combination of them, which combinations a product already has, and
 * the name and SKU the server will give a new variant (catalog
 * `variantDefaultsFromProduct`): values in attribute-name order.
 */

/** One attribute and the values picked for this run. */
export interface OptionSet {
  readonly name: string;
  readonly values: readonly string[];
}

export interface Combination {
  readonly key: string;
  readonly attributes: Readonly<Record<string, string>>;
}

/** More combinations than this are refused: split the run. */
export const MAX_COMBINATIONS = 120;

/** One saved value of an attribute, with its colour swatch when it has one. */
export interface AttributeValue {
  readonly value: string;
  readonly color?: string | undefined;
}

/**
 * An attribute's values (`values`: `[{ value, color, display_order }]` or
 * plain strings) in display order, each once whatever its case.
 */
export function attributeValueRows(record: ErpRecord): AttributeValue[] {
  const raw = record['values'];
  if (!Array.isArray(raw)) return [];
  const rows = raw
    .map((item, index) => {
      if (typeof item === 'string') return { value: item.trim(), color: '', order: index };
      if (item && typeof item === 'object') {
        const row = item as Record<string, unknown>;
        const order = Number(row['display_order']);
        return {
          value: str(row['value']),
          color: str(row['color']),
          order: Number.isFinite(order) ? order : index,
        };
      }
      return { value: '', color: '', order: index };
    })
    .filter((row) => row.value);
  rows.sort((a, b) => a.order - b.order);
  const seen = new Set<string>();
  return rows
    .filter((row) => {
      const k = row.value.toLowerCase();
      if (seen.has(k)) return false;
      seen.add(k);
      return true;
    })
    .map((row) => (row.color ? { value: row.value, color: row.color } : { value: row.value }));
}

/** An attribute's value list, in display order. */
export function attributeValuesOf(record: ErpRecord): string[] {
  return attributeValueRows(record).map((row) => row.value);
}

/** The `values` the server stores for a list: `[{ value, color? }]`, in order. */
export function attributeValuesPayload(rows: readonly AttributeValue[]) {
  return rows.map((row) =>
    row.color ? { value: row.value, color: row.color } : { value: row.value },
  );
}

/** Values typed as "S, M, L" (commas or new lines), trimmed and without repeats. */
export function parseValueList(text: string): string[] {
  const seen = new Set<string>();
  return text
    .split(/[,\n]/)
    .map((v) => v.trim())
    .filter((v) => {
      const k = v.toLowerCase();
      if (!v || seen.has(k)) return false;
      seen.add(k);
      return true;
    });
}

/** A combination's identity, whatever the case or attribute order. */
export function combinationKey(attributes: Readonly<Record<string, unknown>>): string {
  return Object.entries(attributes)
    .map(([name, value]) => [name.trim().toLowerCase(), str(value).toLowerCase()] as const)
    .filter(([name, value]) => name && value)
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([name, value]) => `${name}=${value}`)
    .join('|');
}

/**
 * Every combination of the picked values, each once whatever the case of its
 * values; an attribute with none picked is left out.
 */
export function combinations(options: readonly OptionSet[]): Combination[] {
  const used = options.filter((o) => o.name.trim() && o.values.length > 0);
  if (used.length === 0) return [];
  let acc: Record<string, string>[] = [{}];
  for (const option of used) {
    const next: Record<string, string>[] = [];
    for (const partial of acc) {
      for (const value of option.values) next.push({ ...partial, [option.name.trim()]: value });
    }
    acc = next;
  }
  const seen = new Set<string>();
  const out: Combination[] = [];
  for (const attributes of acc) {
    const key = combinationKey(attributes);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ key, attributes });
  }
  return out;
}

/** The first attribute name two picked options share (any case), else null. */
export function repeatedOptionName(options: readonly OptionSet[]): string | null {
  const seen = new Set<string>();
  for (const option of options) {
    const name = option.name.trim();
    if (!name || option.values.length === 0) continue;
    const key = name.toLowerCase();
    if (seen.has(key)) return name;
    seen.add(key);
  }
  return null;
}

export function combinationCount(options: readonly OptionSet[]): number {
  const used = options.filter((o) => o.name.trim() && o.values.length > 0);
  return used.length === 0 ? 0 : used.reduce((n, o) => n * o.values.length, 1);
}

/** Keys of the combinations a product's variants already carry (`attributes` maps). */
export function existingCombinationKeys(variants: readonly ErpRecord[]): Set<string> {
  const out = new Set<string>();
  for (const variant of variants) {
    const attrs = variant['attributes'];
    if (attrs && typeof attrs === 'object' && !Array.isArray(attrs)) {
      const key = combinationKey(attrs as Record<string, unknown>);
      if (key) out.add(key);
    }
  }
  return out;
}

const byName = (attributes: Readonly<Record<string, string>>) =>
  Object.keys(attributes)
    .sort()
    .map((k) => attributes[k]!.trim())
    .filter(Boolean);

/** "Tee - Red / M": the product name, then the values in attribute-name order. */
export function previewVariantName(
  productName: string,
  attributes: Readonly<Record<string, string>>,
): string {
  const values = byName(attributes);
  const name = productName.trim();
  return values.length ? `${name} - ${values.join(' / ')}` : name;
}

function skuToken(text: string, max: number): string {
  return (text.toUpperCase().match(/[A-Z0-9]/g) ?? []).slice(0, max).join('');
}

function skuBase(sku: string): string {
  let out = '';
  for (const ch of sku.trim().toUpperCase()) {
    if (/[A-Z0-9]/.test(ch)) out += ch;
    else if ((ch === '-' || ch === ' ' || ch === '_') && out && !out.endsWith('-')) out += '-';
    if (out.length >= 24) break;
  }
  return out.replace(/^-+|-+$/g, '');
}

/**
 * The SKU the server will try first ("TEE-RED-M"); the server adds `-2`,
 * `-3`… when it is taken, so this is a preview, not a promise.
 */
export function previewVariantSku(
  product: { readonly sku: string; readonly name: string },
  attributes: Readonly<Record<string, string>>,
): string {
  const base = skuBase(product.sku) || skuToken(product.name, 6) || 'VAR';
  const tokens = byName(attributes)
    .map((v) => skuToken(v, 8))
    .filter(Boolean);
  return tokens.length ? [base, ...tokens].join('-') : `${base}-····`;
}
