import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { transferLink } from '@erp/kit/transferDraft';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import {
  groupTransfers,
  lowItems,
  toSuggestion,
  type DraftLine,
  type ReorderPlan,
  type Suggestion,
  type TransferGroup,
} from './reorder';

const CHUNK = 200;

async function byIds(
  entity: string,
  ids: readonly string[],
  fields: readonly string[],
  signal: AbortSignal,
): Promise<ReadonlyMap<string, ErpRecord>> {
  const unique = [...new Set(ids.filter(Boolean))];
  const out = new Map<string, ErpRecord>();
  for (let start = 0; start < unique.length; start += CHUNK) {
    const res = await listEntities(entity, {
      size: CHUNK,
      filter: { id: { $in: unique.slice(start, start + CHUNK) } },
      fields,
      signal,
    });
    for (const row of res.items) out.set(String(row.id), row);
  }
  return out;
}

export interface ReorderData {
  /** Items that are low, moved ones included. */
  readonly count: number;
  readonly transfers: readonly TransferGroup[];
  readonly suggestions: readonly Suggestion[];
  readonly vendors: ReadonlyMap<string, ErpRecord>;
  /** Warehouse names by id. */
  readonly warehouses: ReadonlyMap<string, string>;
}

/** The plan with the names of its suppliers and warehouses. */
export async function loadReorder(signal: AbortSignal): Promise<ReorderData> {
  const plan = await callErpFunction<ReorderPlan>('getReorderPlan', {}, signal);
  const suggestions = plan.purchases.map(toSuggestion);
  const [vendors, warehouses] = await Promise.all([
    byIds(
      'Vendor',
      suggestions.map((s) => s.supplierId),
      ['id', 'name', 'status', 'archived'],
      signal,
    ),
    byIds(
      'Warehouse',
      [
        ...suggestions.map((s) => s.warehouseId),
        ...plan.transfers.flatMap((t) => [t.from_warehouse_id, t.to_warehouse_id]),
      ],
      ['id', 'name'],
      signal,
      // Names only: without the right to list warehouses the plan still works.
    ).catch(() => new Map<string, ErpRecord>()),
  ]);
  return {
    count: lowItems(plan),
    transfers: groupTransfers(plan.transfers),
    suggestions,
    vendors,
    warehouses: new Map([...warehouses].map(([id, row]) => [id, str(row['name'])])),
  };
}

export interface DraftedOrder {
  readonly id: string;
  readonly order_number: string;
  readonly supplier_id: string;
  readonly warehouse_id?: string;
  readonly lines: number;
}

export interface DraftResult {
  readonly orders: readonly DraftedOrder[];
  readonly skipped?: readonly {
    readonly supplier_id?: string;
    readonly items: number;
    readonly reason: string;
  }[];
}

/** Drafts the lines' orders once: a retry with the same id returns the first try's orders. */
export function draftReorder(requestId: string, lines: readonly DraftLine[]): Promise<DraftResult> {
  return callErpFunction<DraftResult>('draftReorderOrders', { request_id: requestId, lines });
}

/** The new transfer form filled in with what the group moves. */
export function transferGroupLink(group: TransferGroup): string {
  return transferLink({
    from: group.from,
    to: group.to,
    items: group.items.map((t) => ({
      productId: t.product_id,
      variantId: str(t.product_variant_id),
      quantity: t.quantity,
    })),
  });
}
