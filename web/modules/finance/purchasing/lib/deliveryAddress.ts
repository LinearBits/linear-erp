import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';

const PLACE = ['address', 'city', 'state', 'postal_code', 'country'];

function placeLine(record: Readonly<Record<string, unknown>>): string {
  const place = PLACE.map((key) => str(record[key])).filter(Boolean);
  return place.length ? [str(record['name']), ...place].filter(Boolean).join(', ') : '';
}

/** One line: "North warehouse, 4 Dock Road, Giza, Egypt"; blank without an address. */
export function warehouseAddress(warehouse: ErpRecord): string {
  return placeLine(warehouse);
}

/** The order's own delivery address; blank when it goes to the company's. */
export function orderDeliveryAddress(order: ErpRecord): string {
  const to = order['shipping_address'];
  return to && typeof to === 'object' ? placeLine(to as Record<string, unknown>) : '';
}
