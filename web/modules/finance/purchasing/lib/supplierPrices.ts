import { callErpFunction } from '@erp-platform/api/client';

export interface PricedItem {
  readonly supplier_id: string;
  readonly product_id: string;
  readonly product_variant_id?: string | undefined;
  readonly quantity: number;
}

/** The price on the supplier's list for an item's quantity, for one unit. */
export interface SupplierPrice {
  readonly unit_price: number;
  readonly currency: string;
  readonly min_quantity: number;
  readonly supplier_sku?: string;
  readonly lead_time_days?: number;
}

/** What the suppliers' lists say today for each item, in order; the company's currency unless named. */
export async function fetchSupplierPrices(
  items: readonly PricedItem[],
  currency: string | undefined,
  signal: AbortSignal,
): Promise<readonly (SupplierPrice | null)[]> {
  if (items.length === 0) return [];
  const answer = await callErpFunction<{ prices?: readonly (SupplierPrice | null)[] }>(
    'getSupplierPrices',
    { items, ...(currency ? { currency } : {}) },
    signal,
  );
  return answer.prices ?? [];
}
