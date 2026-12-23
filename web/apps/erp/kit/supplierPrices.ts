import type { ErpRecord } from './entity';
import { isoDayOf } from './days';
import { packLabel } from './itemUnits';
import { num, str } from './supplyStock';

/** A price on a supplier's list (`VendorItem`). */
export interface ListedPrice {
  readonly id: string;
  readonly supplierId: string;
  readonly productId: string;
  readonly variantId: string;
  readonly code: string;
  readonly price: number;
  /** The pack the price is for ("Case of 12"); empty when it is for one unit. */
  readonly pack: string;
  readonly currency: string;
  /** The quantity it starts at, counted in packs when it is for a pack; 0 for any. */
  readonly from: number;
  readonly leadDays: number;
  readonly starts: string;
  readonly ends: string;
}

export const PRICE_FIELDS = [
  'id',
  'vendor_id',
  'product_id',
  'product_variant_id',
  'supplier_sku',
  'unit_price',
  'currency',
  'unit_of_measure',
  'units_per_pack',
  'min_quantity',
  'lead_time_days',
  'valid_from',
  'valid_to',
];

const packName = (row: ErpRecord): string => {
  const units = num(row['units_per_pack']);
  return units > 0 ? packLabel({ name: str(row['unit_of_measure']), units }) : '';
};

/** The prices that still count or are to come, cheapest first within a currency. */
export function currentPrices(rows: readonly ErpRecord[], today: string): ListedPrice[] {
  return rows
    .map((row) => ({
      id: String(row.id),
      supplierId: str(row['vendor_id']),
      productId: str(row['product_id']),
      variantId: str(row['product_variant_id']),
      code: str(row['supplier_sku']),
      price: num(row['unit_price']),
      pack: packName(row),
      currency: str(row['currency']),
      from: num(row['min_quantity']),
      leadDays: num(row['lead_time_days']),
      starts: isoDayOf(row['valid_from']) ?? '',
      ends: isoDayOf(row['valid_to']) ?? '',
    }))
    .filter((p) => !p.ends || p.ends >= today)
    .sort((a, b) => a.currency.localeCompare(b.currency) || a.price - b.price || a.from - b.from);
}
