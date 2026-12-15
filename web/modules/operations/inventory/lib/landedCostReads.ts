import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';

const RECEIPTS_SHOWN = 200;
const RECEIPT_FIELDS = [
  'id',
  'receipt_number',
  'supplier_name',
  'warehouse_name',
  'received_at',
  'invoice_amount',
  'status',
];

export interface LandedReceipts {
  readonly items: readonly ErpRecord[];
  readonly total: number;
  /** Ids of the receipts in `items` that already have landed costs. */
  readonly allocated: readonly string[];
}

/**
 * The latest received deliveries, and which of them already have landed
 * costs. That is asked of the server by receipt: the page lists only its
 * latest allocations, so an older one would leave its receipt looking open.
 */
export async function loadLandedReceipts(signal: AbortSignal): Promise<LandedReceipts> {
  const page = await listEntities('GoodsReceipt', {
    size: RECEIPTS_SHOWN,
    sort: '-received_at',
    filter: { status: 'received' },
    fields: RECEIPT_FIELDS,
    signal,
  });
  const ids = page.items.map((r) => String(r.id));
  if (ids.length === 0) return { items: page.items, total: page.total, allocated: [] };
  const costs = await collectPages((p, size) =>
    listEntities('LandedCost', {
      page: p,
      size,
      filter: { goods_receipt_id: { $in: ids } },
      fields: ['id', 'goods_receipt_id'],
      signal,
    }),
  );
  return {
    items: page.items,
    total: page.total,
    allocated: [...new Set(costs.items.map((c) => str(c['goods_receipt_id'])))],
  };
}
