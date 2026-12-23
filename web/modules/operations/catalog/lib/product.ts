import type { SortValue } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { HEALTH_TONE, num, str, type StockHealth } from '@erp/kit/supplyStock';
import { CHIP_TONE, type ChipTone } from '@erp/components/tones';

export const PRODUCT_TYPES = [
  { value: 'standard', label: 'Standard' },
  { value: 'variant', label: 'Has variants' },
  { value: 'service', label: 'Service' },
  { value: 'digital', label: 'Digital' },
  { value: 'bundle', label: 'Bundle or recipe' },
] as const;

export function productTypeLabel(type: unknown): string {
  return PRODUCT_TYPES.find((t) => t.value === type)?.label ?? 'Standard';
}

const NO_STOCK_TYPES: readonly string[] = ['service', 'digital', 'bundle'];

/** Products that hold stock: services and digital goods do not, and a bundle's parts do. */
export function holdsStock(product: ErpRecord): boolean {
  return (
    product['track_inventory'] !== false && !NO_STOCK_TYPES.includes(str(product['product_type']))
  );
}

/** One priced thing sold from its parts: a gift box, a combo, a recipe. */
export function isBundle(product: ErpRecord): boolean {
  return str(product['product_type']) === 'bundle';
}

export type PricingMode = 'same' | 'extra' | 'fixed';

/** A variant's pricing mode; an empty or unknown one sells at the product's price. */
export function pricingModeOf(variant: ErpRecord): PricingMode {
  const mode = str(variant['pricing_mode']);
  return mode === 'extra' || mode === 'fixed' ? mode : 'same';
}

/**
 * A variant's selling price as the till charges it (sales
 * `variantCatalogUnitPrice`): the product's plus the extra (never below 0),
 * its own price when above 0, otherwise the product's.
 */
export function variantPrice(product: ErpRecord, variant: ErpRecord): number {
  const base = num(product['price']);
  switch (pricingModeOf(variant)) {
    case 'extra':
      return Math.max(0, base + num(variant['price_extra']));
    case 'fixed': {
      const own = num(variant['price']);
      return own > 0 ? own : base;
    }
    default:
      return base;
  }
}

/** The `Chip` tone for a stock health (chips call the neutral tone `default`). */
export function healthChipTone(health: StockHealth): ChipTone {
  return CHIP_TONE[HEALTH_TONE[health]];
}

export type MarginTone = 'bad' | 'warn' | 'good';

/** A loss or break-even reads bad, under 15% thin, anything above healthy. */
export function marginTone(margin: number): MarginTone {
  return margin <= 0 ? 'bad' : margin < 15 ? 'warn' : 'good';
}

/** "23.5%": a margin to one decimal, in the viewer's locale. */
export function formatMargin(margin: number): string {
  return formatPercent(margin, 1);
}

export const CATALOG_STATUSES = [
  { value: '', label: 'All' },
  { value: 'active', label: 'Active', tone: 'good' as const },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' as const },
] as const;

export type CatalogStatus = (typeof CATALOG_STATUSES)[number]['value'];

/** The catalog's `?status=` filter; anything else shows every product. */
export function catalogStatus(raw: string | null): CatalogStatus {
  return raw === 'active' || raw === 'inactive' ? raw : '';
}

export const CATALOG_SORTS = [
  { value: 'name', label: 'Name' },
  { value: '-created_at', label: 'Newest' },
  { value: '-updated_at', label: 'Recently changed' },
] as const;

export type CatalogSort = (typeof CATALOG_SORTS)[number]['value'];

export function isCatalogSort(value: unknown): value is CatalogSort {
  return CATALOG_SORTS.some((s) => s.value === value);
}

/** What `bulkUpdateProducts` reports; a refused row comes back as "product <id>: reason". */
export interface BulkUpdateResult {
  readonly updated?: number;
  readonly total?: number;
  readonly errors?: readonly string[];
}

/**
 * The toast after a bulk update: a success only when every product took the
 * change, otherwise how many did and the first reason, naming its product.
 */
export function bulkUpdateToast(
  result: BulkUpdateResult | null | undefined,
  requested: number,
  names: ReadonlyMap<string, string>,
): {
  readonly message: string;
  readonly tone: 'success' | 'info' | 'error';
  readonly updated: number;
} {
  const errors = result?.errors ?? [];
  const total = result?.total ?? requested;
  const updated = result?.updated ?? Math.max(0, total - errors.length);
  if (errors.length === 0 && updated >= total) {
    return { message: `Updated ${countOf(requested, 'product')}.`, tone: 'success', updated };
  }
  const reason = (errors[0] ?? '').replace(
    /^product (\S+): /,
    (_, id: string) => `${names.get(id) ?? 'A product'}: `,
  );
  return {
    message: `Updated ${formatCount(updated)} of ${countOf(total, 'product')}.${reason ? ` ${reason}` : ''}`,
    tone: updated > 0 ? 'info' : 'error',
    updated,
  };
}

/** A tax rate typed for a bulk update, or why it cannot be used; blank keeps each product's rate. */
export function taxRateOf(text: string): { readonly rate: number | null; readonly error: string } {
  const trimmed = text.trim();
  if (trimmed === '') return { rate: null, error: '' };
  const rate = Number(trimmed);
  return Number.isFinite(rate) && rate >= 0 && rate <= 100
    ? { rate, error: '' }
    : { rate: null, error: 'Enter a rate from 0 to 100, or leave it blank.' };
}

interface HistoryEntry {
  readonly id: string;
  readonly at: string;
  readonly by: string;
  readonly reason: string;
  readonly fields: readonly string[];
  readonly variant: boolean;
  readonly rollback: boolean;
}

const HIDDEN_FIELDS = new Set(['updated_at', 'version', 'updated_by_id', 'raw_payload']);

/** `productEditHistory` (action list) as display rows, newest first. */
export function readHistory(raw: unknown): { entries: HistoryEntry[]; total: number } {
  const body = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const items = Array.isArray(body['items']) ? (body['items'] as Record<string, unknown>[]) : [];
  const entries = items
    .map((item) => ({
      id: str(item['id']),
      at: str(item['created_at']),
      by: str(item['edited_by']) || str(item['created_by']),
      reason: str(item['edit_reason']),
      fields: (Array.isArray(item['changed_fields']) ? (item['changed_fields'] as unknown[]) : [])
        .map(str)
        .filter((f) => f && !HIDDEN_FIELDS.has(f)),
      variant: str(item['entity_type']) === 'productvariant' || Boolean(str(item['variant_id'])),
      rollback: item['is_rollback'] === true,
    }))
    .sort((a, b) => b.at.localeCompare(a.at));
  return { entries, total: typeof body['total'] === 'number' ? body['total'] : entries.length };
}

/** "Price, cost price and 2 more" for a changed-field list. */
export function describeFields(fields: readonly string[], shown = 3): string {
  const labels = fields.map((f) => f.replace(/_id$/, '').replace(/_/g, ' '));
  if (labels.length === 0) return 'Saved';
  const head = labels.slice(0, shown);
  const rest = labels.length - head.length;
  const text =
    rest > 0
      ? `${head.join(', ')} and ${rest} more`
      : head.length > 1
        ? `${head.slice(0, -1).join(', ')} and ${head[head.length - 1]}`
        : head[0]!;
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** On-hand per variant (`''` for stock held on the product itself), across warehouses. */
export function onHandByVariant(levels: readonly ErpRecord[]): Map<string, number> {
  const out = new Map<string, number>();
  for (const row of levels) {
    const variant = str(row['product_variant_id']);
    out.set(variant, (out.get(variant) ?? 0) + num(row['quantity_on_hand']));
  }
  return out;
}

/**
 * The movement types among `rows`, most frequent first, and the picked type
 * while it can still be picked (two or more types); otherwise every type.
 */
export function movementTypeFilter(
  rows: readonly ErpRecord[],
  picked: string,
): { readonly types: readonly (readonly [string, number])[]; readonly active: string } {
  const counts = new Map<string, number>();
  for (const row of rows) {
    const type = str(row['movement_type']);
    counts.set(type, (counts.get(type) ?? 0) + 1);
  }
  const types = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  return { types, active: types.length > 1 && counts.has(picked) ? picked : '' };
}

/** When a movement happened: its move time, else when it was recorded. */
export const movedAt = (row: ErpRecord): string => str(row['moved_at']) || str(row['created_at']);

const MOVEMENT_SORT: Readonly<Record<string, (row: ErpRecord) => string | number>> = {
  moved_at: movedAt,
  quantity: (row) => num(row['quantity']),
};

/** Movements by `moved_at` or `quantity` (`-` for descending); any other sort keeps their order. */
export function sortMovements(rows: readonly ErpRecord[], sort: SortValue): readonly ErpRecord[] {
  return sortRowsBy(rows, sort, MOVEMENT_SORT);
}

export interface SupplierPurchases {
  readonly supplierId: string;
  readonly orders: number;
  readonly quantity: number;
  readonly received: number;
  /** Unit price on the latest order. */
  readonly lastPrice: number;
  /** Quantity-weighted unit price over every order. */
  readonly averagePrice: number;
  readonly lastOrdered: string;
  readonly currency: string;
}

const NOT_BOUGHT = new Set(['cancelled', 'rejected']);

/**
 * What was ordered of a product from each supplier, one row per supplier and
 * currency so prices in different currencies are never averaged together:
 * purchase order lines joined to their orders (cancelled and rejected orders
 * left out; an order without a currency counts as `fallbackCurrency`),
 * latest buy first.
 */
export function purchasesBySupplier(
  lines: readonly ErpRecord[],
  orders: ReadonlyMap<string, ErpRecord>,
  fallbackCurrency = '',
): SupplierPurchases[] {
  const map = new Map<
    string,
    {
      supplierId: string;
      orders: Set<string>;
      quantity: number;
      received: number;
      spend: number;
      lastPrice: number;
      lastOrdered: string;
      currency: string;
    }
  >();
  for (const line of lines) {
    const order = orders.get(str(line['purchase_order_id']));
    if (!order || NOT_BOUGHT.has(str(order['status']))) continue;
    const supplierId = str(order['supplier_id']);
    if (!supplierId) continue;
    const currency = str(order['currency']) || fallbackCurrency;
    const key = `${supplierId}|${currency}`;
    const quantity = num(line['quantity']);
    const price = num(line['unit_price']);
    const when = str(order['issued_at']) || str(order['created_at']) || str(line['created_at']);
    const entry = map.get(key) ?? {
      supplierId,
      orders: new Set<string>(),
      quantity: 0,
      received: 0,
      spend: 0,
      lastPrice: 0,
      lastOrdered: '',
      currency,
    };
    entry.orders.add(str(order.id));
    entry.quantity += quantity;
    entry.received += num(line['received_quantity']);
    entry.spend += quantity * price;
    if (when >= entry.lastOrdered) {
      entry.lastOrdered = when;
      entry.lastPrice = price;
    }
    map.set(key, entry);
  }
  return [...map.values()]
    .map((e) => ({
      supplierId: e.supplierId,
      orders: e.orders.size,
      quantity: e.quantity,
      received: e.received,
      lastPrice: e.lastPrice,
      averagePrice: e.quantity > 0 ? e.spend / e.quantity : 0,
      lastOrdered: e.lastOrdered,
      currency: e.currency,
    }))
    .sort((a, b) => b.lastOrdered.localeCompare(a.lastOrdered));
}

export const PRODUCT_TABS = [
  { value: '', label: 'Overview' },
  { value: 'variants', label: 'Variants' },
  { value: 'parts', label: 'Made of' },
  { value: 'stock', label: 'Stock' },
  { value: 'movements', label: 'Movements' },
  { value: 'suppliers', label: 'Suppliers' },
  { value: 'pricing', label: 'Pricing' },
] as const;

export type ProductTab = (typeof PRODUCT_TABS)[number]['value'];

export function productTab(raw: string | null): ProductTab {
  return PRODUCT_TABS.find((t) => t.value === raw)?.value ?? '';
}
