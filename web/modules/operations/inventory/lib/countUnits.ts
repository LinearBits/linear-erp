import { callErpFunction } from '@erp-platform/api/client';
import type { CountedBatch } from './countSession';

/** What the books have of one item at the count: its serial numbers or batches. */
export interface CountUnits {
  readonly tracks_serials: boolean;
  readonly tracks_batches: boolean;
  readonly serial_numbers: readonly string[];
  readonly batches: readonly CountedBatch[];
  readonly blind?: boolean;
}

export const readCountUnits = (
  countId: string,
  productId: string,
  variantId: string,
  signal?: AbortSignal,
) =>
  callErpFunction<CountUnits>(
    'getStockCountUnits',
    {
      stock_count_id: countId,
      product_id: productId,
      ...(variantId ? { product_variant_id: variantId } : {}),
    },
    signal,
  );
