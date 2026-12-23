import { callErpFunction } from '@erp-platform/api/client';
import { packLabel, type ItemUnit } from '@erp/kit/itemUnits';
import { formatMoney, formatQuantity } from '@erp/kit/format';

export interface PricedItem {
  readonly supplier_id: string;
  readonly product_id: string;
  readonly product_variant_id?: string | undefined;
  /** In the item's own unit. */
  readonly quantity: number;
  /** The pack it is ordered in, whose own price comes first. */
  readonly unit_of_measure?: string | undefined;
}

/** The price on the supplier's list for an item's quantity, for one unit. */
export interface SupplierPrice {
  readonly unit_price: number;
  readonly currency: string;
  readonly min_quantity: number;
  readonly supplier_sku?: string;
  readonly lead_time_days?: number;
  /** The pack the supplier prices, when they price one; `min_quantity` counts these. */
  readonly unit_of_measure?: string;
  readonly units_per_pack?: number;
  readonly pack_price?: number;
}

/** What the listed price makes one `unit` of the item cost. */
export function listedPriceOf(listed: SupplierPrice, unit: ItemUnit | null): number {
  const size = unit?.units ?? 1;
  const packSize = listed.units_per_pack ?? 0;
  if (packSize > 0 && listed.pack_price !== undefined) {
    if (packSize === size) return listed.pack_price;
    return roundPrice((listed.pack_price / packSize) * size);
  }
  return unit ? roundPrice(listed.unit_price * size) : listed.unit_price;
}

const roundPrice = (price: number) => Math.round((price + Number.EPSILON) * 10_000) / 10_000;

/** "$24.00 a Case of 12 for 10 or more", or just the price for one of the item's own unit. */
export function listedPriceText(listed: SupplierPrice): string {
  const from = listed.min_quantity > 0 ? ` for ${formatQuantity(listed.min_quantity)} or more` : '';
  if (listed.units_per_pack && listed.unit_of_measure && listed.pack_price !== undefined) {
    const pack = packLabel({ name: listed.unit_of_measure, units: listed.units_per_pack });
    return `${formatMoney(listed.pack_price, listed.currency)} a ${pack}${from}`;
  }
  return `${formatMoney(listed.unit_price, listed.currency)}${from}`;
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
