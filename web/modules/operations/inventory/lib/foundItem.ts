import { str } from '@erp/kit/supplyStock';
import type { ItemUnit } from '@erp/kit/itemUnits';
import { callErpFunction } from '@erp-platform/api/client';

/** What a code that is on no line of the sheet belongs to. */
export interface FoundItem {
  readonly productId: string;
  readonly variantId: string;
  /** The code is the serial number of one unit of it. */
  readonly serial: string;
  readonly pack: ItemUnit | null;
}

interface Match {
  readonly entityType?: string;
  readonly entityId?: string;
  readonly product_id?: string;
  readonly variant_id?: string;
  readonly pack_name?: string;
  readonly pack_units?: number;
}

/** The item a scanned code belongs to, whichever warehouse the books have it in. */
export async function findByCode(code: string): Promise<FoundItem | null> {
  const found = await callErpFunction<{ readonly matches?: readonly Match[] | null }>(
    'lookupBarcode',
    { barcode: code, first_match: true },
  );
  for (const match of found.matches ?? []) {
    const id = str(match.entityId);
    const pack =
      match.pack_name && match.pack_units
        ? { name: match.pack_name, units: match.pack_units }
        : null;
    if (match.entityType === 'product') return { productId: id, variantId: '', serial: '', pack };
    if (match.entityType === 'variant') {
      return { productId: str(match.product_id), variantId: id, serial: '', pack };
    }
    if (match.entityType === 'serial' && match.product_id) {
      return {
        productId: match.product_id,
        variantId: str(match.variant_id),
        serial: code,
        pack: null,
      };
    }
  }
  return null;
}
