import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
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

export interface ReceiptCosts {
  readonly count: number;
  readonly total: number;
  readonly references?: readonly string[];
}

export interface LandedReceipts {
  readonly items: readonly ErpRecord[];
  readonly total: number;
  /** The landed costs each receipt in `items` carries, reversed ones left out. */
  readonly costs: ReadonlyMap<string, ReceiptCosts>;
  readonly incomplete?: boolean;
}

/**
 * The latest received deliveries, and the landed costs they already carry.
 * That is asked of the server by receipt: the page lists only its latest
 * allocations, so an older one would leave its receipt looking open.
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
  const totals = new Map<string, ReceiptCosts>();
  if (ids.length === 0) return { items: page.items, total: page.total, costs: totals };
  const costs = await collectPages((p, size) =>
    listEntities('LandedCost', {
      page: p,
      size,
      filter: { goods_receipt_id: { $in: ids } },
      fields: ['id', 'goods_receipt_id', 'total_cost', 'status', 'bill_reference'],
      signal,
    }),
  );
  for (const cost of costs.items) {
    if (str(cost['status']) === 'reversed') continue;
    const receipt = str(cost['goods_receipt_id']);
    const before = totals.get(receipt);
    const reference = str(cost['bill_reference']).trim();
    totals.set(receipt, {
      count: (before?.count ?? 0) + 1,
      total: (before?.total ?? 0) + num(cost['total_cost']),
      ...(reference
        ? { references: [...(before?.references ?? []), reference] }
        : before?.references
          ? { references: before.references }
          : {}),
    });
  }
  return { items: page.items, total: page.total, costs: totals, incomplete: costs.truncated };
}
