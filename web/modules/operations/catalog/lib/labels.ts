import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
import { isCode128Encodable } from './code128';
import { variantPrice } from './product';

/** A label stock: sheets of A4 labels, or one label per page on a label printer roll. */
export interface LabelPreset {
  readonly id: string;
  readonly label: string;
  /** Label size in millimetres. */
  readonly width: number;
  readonly height: number;
  readonly columns: number;
  readonly rows: number;
  /** Page size in millimetres; a roll prints one label per page. */
  readonly pageWidth: number;
  readonly pageHeight: number;
  readonly marginTop: number;
  readonly marginLeft: number;
  readonly gapX: number;
  readonly gapY: number;
}

export const LABEL_PRESETS: readonly LabelPreset[] = [
  {
    id: 'a4-21',
    label: 'A4 · 21 labels, 63.5 × 38.1 mm',
    width: 63.5,
    height: 38.1,
    columns: 3,
    rows: 7,
    pageWidth: 210,
    pageHeight: 297,
    marginTop: 15.15,
    marginLeft: 7.2,
    gapX: 2.5,
    gapY: 0,
  },
  {
    id: 'a4-24',
    label: 'A4 · 24 shelf labels, 70 × 37 mm',
    width: 70,
    height: 37,
    columns: 3,
    rows: 8,
    pageWidth: 210,
    pageHeight: 297,
    marginTop: 0.5,
    marginLeft: 0,
    gapX: 0,
    gapY: 0,
  },
  {
    id: 'a4-65',
    label: 'A4 · 65 small labels, 38.1 × 21.2 mm',
    width: 38.1,
    height: 21.2,
    columns: 5,
    rows: 13,
    pageWidth: 210,
    pageHeight: 297,
    marginTop: 10.7,
    marginLeft: 4.65,
    gapX: 2.5,
    gapY: 0,
  },
  {
    id: 'roll-50x25',
    label: 'Label printer · 50 × 25 mm',
    width: 50,
    height: 25,
    columns: 1,
    rows: 1,
    pageWidth: 50,
    pageHeight: 25,
    marginTop: 0,
    marginLeft: 0,
    gapX: 0,
    gapY: 0,
  },
];

const DEFAULT_PRESET = LABEL_PRESETS[0]!;

export function presetById(id: string | null | undefined): LabelPreset {
  return LABEL_PRESETS.find((p) => p.id === id) ?? DEFAULT_PRESET;
}

export function labelsPerSheet(preset: LabelPreset): number {
  return preset.columns * preset.rows;
}

/** One thing to label: a product, or one variant of it. */
export interface LabelItem {
  /** `product:<id>` or `variant:<id>`. */
  readonly key: string;
  readonly productId: string;
  readonly name: string;
  readonly variantName: string;
  readonly sku: string;
  readonly barcode: string;
  readonly price: number;
  readonly copies: number;
}

/** What the barcode carries: the barcode when it has one, else the SKU; empty when neither encodes. */
export function labelCode(item: Pick<LabelItem, 'barcode' | 'sku'>): string {
  const barcode = item.barcode.trim();
  if (barcode && isCode128Encodable(barcode)) return barcode;
  const sku = item.sku.trim();
  return sku && isCode128Encodable(sku) ? sku : '';
}

/** Ids from a comma-separated link parameter: trimmed, unique, at most `max`. */
export function parseIdList(raw: string | null, max: number): string[] {
  return [...new Set((raw ?? '').split(',').map((s) => s.trim()))].filter(Boolean).slice(0, max);
}

const MAX_COPIES = 500;

/** Copies typed in a field: a whole number from 0 to MAX_COPIES. */
export function clampCopies(raw: string | number): number {
  const n = Math.floor(Number(raw));
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.min(MAX_COPIES, n);
}

/**
 * The labels laid out on sheets: each item repeated by its copies, after
 * `skip` empty cells (labels already peeled off a part-used sheet). `null`
 * is an empty cell.
 */
export function layoutSheets(
  items: readonly LabelItem[],
  preset: LabelPreset,
  skip = 0,
): (LabelItem | null)[][] {
  const perSheet = labelsPerSheet(preset);
  const cells: (LabelItem | null)[] = Array.from(
    { length: Math.max(0, Math.min(perSheet - 1, Math.floor(skip))) },
    () => null,
  );
  for (const item of items) {
    for (let i = 0; i < item.copies; i += 1) cells.push(item);
  }
  if (cells.every((c) => c === null)) return [];
  const sheets: (LabelItem | null)[][] = [];
  for (let start = 0; start < cells.length; start += perSheet) {
    const sheet = cells.slice(start, start + perSheet);
    while (sheet.length < perSheet) sheet.push(null);
    sheets.push(sheet);
  }
  return sheets;
}

/** Total labels that print (copies summed). */
export function labelCount(items: readonly LabelItem[]): number {
  return items.reduce((sum, item) => sum + item.copies, 0);
}

/** Items added again keep one row: the copies add up. */
export function mergeLabelItems(
  current: readonly LabelItem[],
  added: readonly LabelItem[],
): LabelItem[] {
  const out = [...current];
  const indexByKey = new Map<string, number>();
  for (let i = 0; i < out.length; i += 1) {
    const key = out[i]!.key;
    if (!indexByKey.has(key)) indexByKey.set(key, i);
  }
  for (const item of added) {
    const at = indexByKey.get(item.key);
    if (at === undefined) {
      indexByKey.set(item.key, out.length);
      out.push(item);
    } else {
      out[at] = { ...out[at]!, copies: clampCopies(out[at]!.copies + item.copies) };
    }
  }
  return out;
}

/** A variant's own part of its name: "Tee - M / Red" under "Tee" is "M / Red". */
export function variantSuffix(productName: string, variantName: string): string {
  const prefix = `${productName} - `;
  return productName && variantName.startsWith(prefix)
    ? variantName.slice(prefix.length)
    : variantName;
}

/**
 * Label rows for products: a product with variants among `variants` gets one
 * row per variant (priced by its pricing mode), any other product one row.
 */
export function labelItemsFor(
  products: readonly ErpRecord[],
  variants: readonly ErpRecord[],
  copies = 1,
): LabelItem[] {
  const variantsByProductId = new Map<string, ErpRecord[]>();
  for (const variant of variants) {
    const pid = str(variant['product_id']);
    const bucket = variantsByProductId.get(pid);
    if (bucket) bucket.push(variant);
    else variantsByProductId.set(pid, [variant]);
  }
  const out: LabelItem[] = [];
  for (const product of products) {
    const productId = str(product.id);
    const name = str(product['name']) || 'Unnamed product';
    const own = variantsByProductId.get(productId);
    if (!own || own.length === 0) {
      out.push({
        key: `product:${productId}`,
        productId,
        name,
        variantName: '',
        sku: str(product['sku']),
        barcode: str(product['barcode']),
        price: num(product['price']),
        copies,
      });
      continue;
    }
    for (const variant of own) {
      out.push({
        key: `variant:${str(variant.id)}`,
        productId,
        name,
        variantName: variantSuffix(name, str(variant['name'])),
        sku: str(variant['sku']),
        barcode: str(variant['barcode']),
        price: variantPrice(product, variant),
        copies,
      });
    }
  }
  return out;
}
