import { useErpResource } from '@erp-platform/api/useErpResource';
import { unitsIn, type ItemUnit } from '@erp/kit/itemUnits';
import { fetchSupplierPrices, type PricedItem, type SupplierPrice } from '../lib/supplierPrices';

interface Line {
  readonly product: string;
  readonly variant: string;
  readonly quantity: string;
  /** The pack `quantity` counts, when it is not the item's own unit. */
  readonly pack?: ItemUnit | null | undefined;
}

const itemKey = (item: PricedItem) =>
  `${item.product_id}|${item.product_variant_id ?? ''}|${item.unit_of_measure ?? ''}`;

/** What `supplier` charges for each line, from their price list. */
export function useSupplierPrices(
  supplier: string,
  currency: string | undefined,
  lines: readonly Line[],
) {
  const asked = lines.map((line) => {
    const quantity = Number(line.quantity);
    return line.product && quantity > 0 && Number.isFinite(quantity)
      ? {
          supplier_id: supplier,
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          quantity: line.pack ? unitsIn(quantity, line.pack.units) : quantity,
          ...(line.pack ? { unit_of_measure: line.pack.name } : {}),
        }
      : null;
  });
  const items = asked.filter((item) => item !== null);
  const read = useErpResource(
    supplier && currency && items.length
      ? `entity:VendorItem:quote:${currency}:${JSON.stringify(items)}`
      : null,
    async (signal) => {
      const prices = await fetchSupplierPrices(items, currency, signal);
      const found = new Map<string, SupplierPrice | null>();
      items.forEach((item, i) => {
        found.set(JSON.stringify(item), prices[i] ?? null);
        found.set(itemKey(item), prices[i] ?? null);
      });
      return found;
    },
    { keepPrevious: `supplier-prices:${supplier}:${currency}` },
  );
  // While a changed quantity is being priced, the line keeps its last price.
  const error = read.error ?? read.lastError ?? null;
  const priceAt = (index: number): SupplierPrice | null => {
    const item = asked[index];
    if (!item || error) return null;
    return read.data?.get(JSON.stringify(item)) ?? read.data?.get(itemKey(item)) ?? null;
  };
  const pending = items.length > 0 && (read.previous === true || read.loading);
  return { priceAt, pending, error, reload: read.reload };
}
