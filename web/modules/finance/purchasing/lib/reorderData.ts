import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import {
  buildSuggestions,
  incomingByItem,
  INCOMING_STATUSES,
  withSupplierPrices,
  type LowStockItem,
  type Suggestion,
} from './reorder';
import { fetchSupplierPrices } from './supplierPrices';

const CHUNK = 200;
const PAGES_PER_CHUNK = 5;
/** Open purchase orders read for what is on order (200 a page). */
const OPEN_ORDER_PAGES = 10;

interface Read {
  readonly items: ErpRecord[];
  /** A page cap cut the read short. */
  readonly truncated: boolean;
}

/** Records whose `key` is one of `ids`, read in chunks of ids, up to five pages each. */
async function byIds(
  entity: string,
  ids: readonly string[],
  fields: readonly string[],
  signal: AbortSignal,
  filter: Record<string, unknown> = {},
  key = 'id',
): Promise<Read> {
  const unique = [...new Set(ids.filter(Boolean))];
  const items: ErpRecord[] = [];
  let truncated = false;
  for (let start = 0; start < unique.length; start += CHUNK) {
    const chunk = unique.slice(start, start + CHUNK);
    for (let page = 1; page <= PAGES_PER_CHUNK; page += 1) {
      const res = await listEntities(entity, {
        page,
        size: 200,
        filter: { ...filter, [key]: { $in: chunk } },
        fields,
        signal,
      });
      items.push(...res.items);
      if (!res.hasMore || res.items.length === 0) break;
      if (page === PAGES_PER_CHUNK) truncated = true;
    }
  }
  return { items, truncated };
}

interface ReorderData {
  /** Items below their reorder level, all of them. */
  readonly count: number;
  readonly suggestions: readonly Suggestion[];
  readonly vendors: ReadonlyMap<string, ErpRecord>;
  /** Low items read; fewer than `count` when the server's cap cut them. */
  readonly read: number;
  /** Fewer items were read than are low: the suggestions are the first ones. */
  readonly lowCut: boolean;
  /** Not every open order line was read: some items may already be on order. */
  readonly onOrderCut: boolean;
}

/** Low stock with sizes, what is on order, and the suppliers to ask. */
export async function loadReorder(signal: AbortSignal): Promise<ReorderData> {
  const low = await callErpFunction<{ count?: number; items?: LowStockItem[] }>(
    'getLowStockItems',
    { limit: 500 },
    signal,
  );
  const items = low.items ?? [];
  const productIds = items.map((i) => i.product_id);
  const variantIds = items.map((i) => str(i.variant_id));
  // What is on order is read from the open orders' lines: reading every
  // line of the products first (open or long received) let old orders crowd
  // the open ones out, and their items were suggested again.
  const [products, variants, open] = await Promise.all([
    byIds(
      'Product',
      productIds,
      [
        'id',
        'name',
        'supplier_id',
        'cost_price',
        'reorder_quantity',
        'max_stock_level',
        'lead_time_days',
      ],
      signal,
    ),
    byIds('ProductVariant', variantIds, ['id', 'cost_price', 'reorder_quantity'], signal),
    productIds.length === 0
      ? Promise.resolve({ items: [] as ErpRecord[], total: 0, truncated: false })
      : collectPages(
          (page, size) =>
            listEntities('PurchaseOrder', {
              page,
              size,
              sort: '-created_at',
              filter: { status: { $in: INCOMING_STATUSES } },
              fields: ['id'],
              signal,
            }),
          { maxPages: OPEN_ORDER_PAGES },
        ),
  ]);
  const openIds = open.items.map((o) => String(o.id));
  const lines = await byIds(
    'PurchaseOrderItem',
    openIds,
    [
      'id',
      'purchase_order_id',
      'product_id',
      'product_variant_id',
      'quantity',
      'received_quantity',
    ],
    signal,
    { product_id: { $in: [...new Set(productIds.filter(Boolean))] } },
    'purchase_order_id',
  );
  const incoming = incomingByItem(lines.items, new Set(openIds));
  const costed = buildSuggestions(
    items,
    new Map(products.items.map((p) => [String(p.id), p])),
    new Map(variants.items.map((v) => [String(v.id), v])),
    incoming,
  );
  const listed = costed.filter((s) => s.supplierId);
  const prices = await fetchSupplierPrices(
    listed.map((s) => ({
      supplier_id: s.supplierId,
      product_id: s.productId,
      ...(s.variantId ? { product_variant_id: s.variantId } : {}),
      quantity: Math.max(s.quantity, 1),
    })),
    undefined,
    signal,
  );
  const suggestions = withSupplierPrices(costed, new Map(listed.map((s, i) => [s.key, prices[i]])));
  const vendors = await byIds(
    'Vendor',
    suggestions.map((s) => s.supplierId),
    ['id', 'name', 'currency', 'status', 'archived'],
    signal,
  );
  const count = low.count ?? items.length;
  return {
    count,
    suggestions,
    vendors: new Map(vendors.items.map((v) => [String(v.id), v])),
    read: items.length,
    lowCut: count > items.length,
    onOrderCut: open.truncated || lines.truncated,
  };
}
