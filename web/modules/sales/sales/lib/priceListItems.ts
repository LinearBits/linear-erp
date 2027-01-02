import type { ErpRecord } from '@erp/kit/entity';

/**
 * A price list's products (linear-erp `PriceListItemsEditorContent`). The
 * items live on the price list itself, in `raw_payload.items` (older rows may
 * carry a top-level `items`); the sales service reads either and refuses a
 * save with a row without a product, a product twice, a price that is not
 * above zero, a negative minimum quantity, or a quantity tier without a
 * quantity or a price above zero.
 */

interface TierDraft {
  readonly key: string;
  readonly minQty: string;
  readonly price: string;
  readonly stored?: Readonly<Record<string, unknown>>;
}

export interface ItemDraft {
  readonly key: string;
  readonly productId: string;
  readonly variantId?: string;
  readonly variantName?: string;
  readonly stored?: Readonly<Record<string, unknown>>;
  readonly productName: string;
  readonly sku: string;
  readonly price: string;
  readonly minQty: string;
  readonly tiers: readonly TierDraft[];
}

export function nextKey(prefix: string): string {
  return `${prefix}-${crypto.randomUUID()}`;
}

const str = (value: unknown): string => {
  if (typeof value === 'number' && Number.isFinite(value)) return String(value);
  return typeof value === 'string' ? value.trim() : '';
};

function objectOf(value: unknown): Record<string, unknown> | null {
  if (value && typeof value === 'object' && !Array.isArray(value))
    return value as Record<string, unknown>;
  if (typeof value === 'string' && value.trim().startsWith('{')) {
    try {
      const parsed: unknown = JSON.parse(value);
      return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
        ? (parsed as Record<string, unknown>)
        : null;
    } catch {
      return null;
    }
  }
  return null;
}

/** Where the list keeps its items: `items`, else `raw_payload.items`. */
function storedItems(record: ErpRecord): readonly Record<string, unknown>[] {
  const pick = (value: unknown) =>
    Array.isArray(value)
      ? value.filter((v): v is Record<string, unknown> => !!v && typeof v === 'object')
      : [];
  const top = pick(record['items']);
  if (top.length) return top;
  return pick(objectOf(record['raw_payload'])?.['items']);
}

export function draftItems(record: ErpRecord): readonly ItemDraft[] {
  return storedItems(record).map((item) => ({
    key: nextKey('i'),
    productId: str(item['product_id']),
    variantId: str(item['variant_id']),
    variantName: str(item['variant_name']),
    stored: item,
    productName: str(item['product_name']),
    sku: str(item['sku']),
    price: str(item['price']),
    minQty: str(item['min_quantity']),
    tiers: (Array.isArray(item['tiers']) ? item['tiers'] : [])
      .filter((t): t is Record<string, unknown> => !!t && typeof t === 'object')
      .map((t) => ({
        key: nextKey('t'),
        minQty: str(t['min_quantity']),
        price: str(t['price']),
        stored: t,
      })),
  }));
}

/** Where a refused save points: a row's product, price, minimum, or one of its breaks. */
export interface ItemsError {
  readonly error: string;
  readonly row: number;
  readonly field: 'product' | 'price' | 'minQty' | 'tier';
  /** The break's key, for a `tier` error. */
  readonly tier?: string | undefined;
}

type ItemsResult =
  | { readonly ok: true; readonly items: readonly Record<string, unknown>[] }
  | ({ readonly ok: false } & ItemsError);

/** Validates the rows into the stored item shape. */
export function itemsPayload(rows: readonly ItemDraft[]): ItemsResult {
  const seen = new Set<string>();
  const items: Record<string, unknown>[] = [];
  for (const [index, row] of rows.entries()) {
    const line = index + 1;
    if (!row.productId) {
      return { ok: false, error: `Row ${line} has no product.`, row: index, field: 'product' };
    }
    const productKey = JSON.stringify([row.productId, row.variantId || '']);
    if (seen.has(productKey)) {
      return {
        ok: false,
        error: `Row ${line} repeats a product already on the list.`,
        row: index,
        field: 'product',
      };
    }
    seen.add(productKey);
    const price = Number(row.price);
    if (!row.price.trim() || !Number.isFinite(price) || price <= 0) {
      return {
        ok: false,
        error: `Row ${line} needs a price above zero.`,
        row: index,
        field: 'price',
      };
    }
    const minQty = row.minQty.trim() === '' ? 0 : Number(row.minQty);
    if (!Number.isFinite(minQty) || minQty < 0) {
      return {
        ok: false,
        error: `Row ${line} has a minimum quantity below zero.`,
        row: index,
        field: 'minQty',
      };
    }
    const quantities = new Set<number>();
    const tiers: { min_quantity: number; price: number }[] = [];
    for (const tier of row.tiers) {
      const qty = Number(tier.minQty);
      const tierPrice = Number(tier.price);
      const savedFraction =
        Number.isFinite(qty) && qty > 0 && qty === Number(tier.stored?.['min_quantity']);
      if (
        (!savedFraction && (!Number.isInteger(qty) || qty < 1)) ||
        !Number.isFinite(tierPrice) ||
        tierPrice <= 0
      ) {
        return {
          ok: false,
          error: `Row ${line} has a quantity break without a whole quantity or a price above zero.`,
          row: index,
          field: 'tier',
          tier: tier.key,
        };
      }
      if (quantities.has(qty)) {
        return {
          ok: false,
          error: `Row ${line} has two breaks at ${qty}.`,
          row: index,
          field: 'tier',
          tier: tier.key,
        };
      }
      quantities.add(qty);
      tiers.push({ ...tier.stored, min_quantity: qty, price: tierPrice });
    }
    tiers.sort((a, b) => a.min_quantity - b.min_quantity);
    const stored = { ...row.stored };
    delete stored['min_quantity'];
    delete stored['tiers'];
    items.push({
      ...stored,
      product_id: row.productId,
      ...(row.variantId ? { variant_id: row.variantId } : {}),
      ...(row.variantId && row.variantName ? { variant_name: row.variantName } : {}),
      ...(row.productName ? { product_name: row.productName } : {}),
      ...(row.sku ? { sku: row.sku } : {}),
      price_type: stored['price_type'] ?? 'absolute',
      price,
      ...(minQty > 0 ? { min_quantity: minQty } : {}),
      ...(tiers.length ? { tiers } : {}),
    });
  }
  return { ok: true, items };
}

/** Whether two drafts would save the same items (keys and catalog names aside). */
export function sameItems(a: readonly ItemDraft[], b: readonly ItemDraft[]): boolean {
  const shape = (rows: readonly ItemDraft[]) =>
    JSON.stringify(
      rows.map((row) => [
        row.productId,
        row.variantId || '',
        row.price.trim(),
        row.minQty.trim(),
        row.tiers.map((tier) => [tier.minQty.trim(), tier.price.trim()]),
      ]),
    );
  return shape(a) === shape(b);
}

/**
 * The save for new items: `raw_payload` with everything it held kept and
 * `items` replaced (the way linear-erp saves a price list), or a top-level
 * `items` for a list that keeps them there.
 */
export function itemsSave(
  record: ErpRecord,
  items: readonly Record<string, unknown>[],
): Record<string, unknown> {
  if (Array.isArray(record['items']) && (record['items'] as unknown[]).length) {
    return { items };
  }
  return { raw_payload: { ...(objectOf(record['raw_payload']) ?? {}), items } };
}

/**
 * The price a quantity pays under one row: the largest break it reaches, else
 * the row's price once the quantity reaches the row's minimum (below it, the
 * list does not price the product), as the server's pricing engine reads it.
 */
export function priceFor(row: ItemDraft, quantity: number): number | null {
  if (!Number.isFinite(quantity) || quantity <= 0) return null;
  const base = Number(row.price);
  const minQty = Number(row.minQty);
  const reachesMin = !(Number.isFinite(minQty) && minQty > 0 && quantity < minQty);
  let best: number | null = reachesMin && Number.isFinite(base) && base > 0 ? base : null;
  let reached = best !== null && minQty > 0 ? minQty : 0;
  for (const tier of row.tiers) {
    const qty = Number(tier.minQty);
    const price = Number(tier.price);
    if (qty > 0 && quantity >= qty && qty > reached && Number.isFinite(price) && price > 0) {
      reached = qty;
      best = price;
    }
  }
  return best;
}

/** The quantity a new break starts at: the next multiple of 10 above the row's highest break. */
export function nextBreakQty(tiers: readonly { readonly minQty: string }[], minQty = ''): number {
  const highest = Math.max(
    0,
    Number(minQty) || 0,
    ...tiers.map((tier) => Number(tier.minQty) || 0),
  );
  return (Math.floor(highest / 10) + 1) * 10;
}

/** Each row with its index, kept when its name or SKU, as listed or in the catalog, contains `needle`. */
export function matchingItems(
  rows: readonly ItemDraft[],
  catalog: ReadonlyMap<string, { readonly name: string; readonly sku: string }> | undefined,
  needle: string,
): readonly { readonly row: ItemDraft; readonly index: number }[] {
  const indexed = rows.map((row, index) => ({ row, index }));
  if (!needle) return indexed;
  return indexed.filter(({ row }) => {
    const known = catalog?.get(row.productId);
    return [row.productName, row.sku, row.variantName, row.variantId, known?.name, known?.sku].some(
      (v) => v?.toLowerCase().includes(needle),
    );
  });
}
