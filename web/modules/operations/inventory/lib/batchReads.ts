import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById } from '@erp-platform/api/client';
import { recordsById } from './stockNames';

export async function batchProducts(
  ids: readonly string[],
  signal: AbortSignal,
  canSeeProducts: boolean,
) {
  if (!canSeeProducts) return new Map<string, ErpRecord>();
  try {
    return await recordsById('Product', ids, ['id', 'name', 'sku'], signal);
  } catch (err) {
    if (signal.aborted) throw err;
    return new Map<string, ErpRecord>();
  }
}

export interface BatchPlace {
  readonly batch_id: string;
  readonly warehouse_id: string;
  readonly warehouse_name: string;
  readonly variant_id: string;
  readonly quantity: number;
}

interface BatchMovement {
  readonly movement_id: string;
  readonly moved_at: string;
  readonly movement_type: string;
  readonly quantity: number;
  readonly warehouse_id: string;
  readonly warehouse_name: string;
  readonly variant_id: string;
  readonly item_name: string;
  readonly reference_type: string;
  readonly reference_id: string;
  readonly reference_number: string;
  readonly supplier_id: string;
  readonly supplier_name: string;
}

export interface BatchTrace {
  readonly batch: {
    readonly id: string;
    readonly batch_number: string;
    readonly product_id: string;
    readonly expiry_date: string;
    readonly status: string;
    readonly hold_reason: string;
    readonly quantity: number;
    readonly created_at: string;
  };
  readonly places: readonly BatchPlace[];
  readonly in_transit: number;
  readonly unrecorded: number;
  readonly movements: readonly BatchMovement[];
  readonly more: boolean;
}

/** A movement of the batch with who it came from or went to. */
export interface TracedMovement extends BatchMovement {
  readonly party: string;
  /** Where its document opens, empty when it has none here. */
  readonly href: string;
  /** The movement is with a customer: a sale, an invoice, a return or a void. */
  readonly customer: boolean;
}

/** Most batches `listBatchStock` takes at once. */
const PLACES_CHUNK = 500;

/** Where each batch's units are, by batch id. */
export async function batchPlaces(
  ids: readonly string[],
  signal?: AbortSignal,
): Promise<Map<string, readonly BatchPlace[]>> {
  const out = new Map<string, BatchPlace[]>();
  for (let start = 0; start < ids.length; start += PLACES_CHUNK) {
    const res = await callErpFunction<{ readonly places: readonly BatchPlace[] }>(
      'listBatchStock',
      { batch_ids: ids.slice(start, start + PLACES_CHUNK) },
      signal,
    );
    for (const place of res.places) {
      out.set(place.batch_id, [...(out.get(place.batch_id) ?? []), place]);
    }
  }
  return out;
}

export const placeName = (place: BatchPlace): string =>
  place.warehouse_id ? place.warehouse_name || 'Unknown warehouse' : 'Warehouse not recorded';

/** A batch's units per warehouse, largest first, variants added together. */
export function unitsPerPlace(
  places: readonly BatchPlace[],
): readonly { readonly id: string; readonly name: string; readonly quantity: number }[] {
  const by = new Map<string, { id: string; name: string; quantity: number }>();
  for (const place of places) {
    const at = by.get(place.warehouse_id);
    if (at) at.quantity += num(place.quantity);
    else {
      by.set(place.warehouse_id, {
        id: place.warehouse_id,
        name: placeName(place),
        quantity: num(place.quantity),
      });
    }
  }
  return [...by.values()].sort((a, b) => b.quantity - a.quantity || a.name.localeCompare(b.name));
}

const recordPath = (module: string, page: string, id: string) =>
  `${erpModulePath(module, page)}?record=${encodeURIComponent(id)}`;

/** The entity a movement's reference names, and where it opens. */
const DOCUMENTS: Readonly<
  Record<
    string,
    {
      readonly entity: 'Sale' | 'Return' | 'Invoice' | 'SalesDelivery';
      readonly href: (id: string) => string;
    }
  >
> = {
  sale: { entity: 'Sale', href: (id) => recordPath('pos', 'sales', id) },
  void_reversal: { entity: 'Sale', href: (id) => recordPath('pos', 'sales', id) },
  return_restock: { entity: 'Return', href: (id) => recordPath('returns', 'refunds', id) },
  invoice: { entity: 'Invoice', href: (id) => salesPath('invoice', id) },
  invoice_void: { entity: 'Invoice', href: (id) => salesPath('invoice', id) },
  sales_delivery: { entity: 'SalesDelivery', href: (id) => salesPath('delivery', id) },
  sales_delivery_return: { entity: 'SalesDelivery', href: (id) => salesPath('delivery', id) },
  credit_note: { entity: 'Invoice', href: (id) => salesPath('credit-note', id) },
  credit_note_void: { entity: 'Invoice', href: (id) => salesPath('credit-note', id) },
};

/** What a count found or missed of a batch refers to the count. */
const STOCK_COUNT_REFERENCES: ReadonlySet<string> = new Set([
  'stock_count',
  'stock_count_found',
  'stock_count_missing',
]);

function salesPath(page: string, id: string): string {
  return `${erpModulePath('sales', page)}?id=${encodeURIComponent(id)}`;
}

/**
 * A batch's trace with the customer of each sale, invoice and return. A role
 * that may not read those documents still sees the movements, without names.
 */
export async function loadBatchTrace(
  batchId: string,
  signal: AbortSignal,
): Promise<{
  readonly trace: BatchTrace;
  readonly movements: readonly TracedMovement[];
  readonly partiesMissing: boolean;
}> {
  const trace = await callErpFunction<BatchTrace>('getBatchTrace', { batch_id: batchId }, signal);
  if (trace.batch.id !== batchId) throw new Error('The returned batch does not match this trace.');
  const wanted = new Map<string, Set<string>>();
  for (const m of trace.movements) {
    const doc = DOCUMENTS[m.reference_type];
    if (!doc || !m.reference_id) continue;
    wanted.set(doc.entity, (wanted.get(doc.entity) ?? new Set()).add(m.reference_id));
  }
  const records = new Map<string, ErpRecord>();
  let partiesMissing = false;
  await Promise.all(
    [...wanted].map(async ([entity, ids]) => {
      try {
        const rows = await fetchEntitiesById(entity, [...ids], signal, ['id', 'customer_name']);
        for (const row of rows) records.set(`${entity}:${String(row.id)}`, row);
      } catch {
        if (signal.aborted) throw new DOMException('Aborted', 'AbortError');
        partiesMissing = true;
      }
    }),
  );
  return {
    trace,
    partiesMissing:
      partiesMissing ||
      trace.movements.some((m) => {
        const doc = DOCUMENTS[m.reference_type];
        return doc && !records.has(`${doc.entity}:${m.reference_id}`);
      }),
    movements: trace.movements.map((m) => {
      const doc = DOCUMENTS[m.reference_type];
      const record = doc ? records.get(`${doc.entity}:${m.reference_id}`) : undefined;
      return {
        ...m,
        party: m.supplier_name || str(record?.['customer_name']),
        customer: doc !== undefined,
        href:
          record && doc
            ? doc.href(m.reference_id)
            : m.reference_id && STOCK_COUNT_REFERENCES.has(m.reference_type)
              ? erpModulePath('inventory', `counts/${encodeURIComponent(m.reference_id)}`)
              : '',
      };
    }),
  };
}

const TRACE_CSV_HEADER = [
  'Date',
  'Movement',
  'Quantity',
  'Warehouse',
  'Item',
  'Document',
  'Supplier or customer',
] as const;

export const batchTraceCsv = (
  movements: readonly TracedMovement[],
  label: (type: string) => string,
) => ({
  header: TRACE_CSV_HEADER,
  rows: movements.map((m) => [
    m.moved_at,
    label(m.movement_type),
    m.quantity,
    m.warehouse_name,
    m.item_name,
    m.reference_number,
    m.party,
  ]),
});
