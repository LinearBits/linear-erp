import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';

/** Pages of 200 matches the trace reads before it says older ones may be missing. */
export const TRACE_PAGES = 25;

/**
 * The movements that name a serial, found by the serial itself: read among the
 * product's newest movements, an old unit would show no history. The search
 * also finds serials this one is part of ("SN-1" in "SN-10"); `serialEvents`
 * keeps the exact ones, so every page of matches is read, newest first.
 */
export function listSerialMovements(productId: string, serial: string, signal?: AbortSignal) {
  return collectPages(
    (page, size) =>
      listEntities('StockMovement', {
        page,
        size,
        sort: '-moved_at',
        filter: { product_id: productId },
        q: serial,
        searchFields: ['serial_number'],
        fields: [
          'id',
          'movement_type',
          'quantity',
          'warehouse_name',
          'reference_number',
          'serial_number',
          'moved_at',
          'created_at',
        ],
        signal,
      }),
    { maxPages: TRACE_PAGES },
  );
}
