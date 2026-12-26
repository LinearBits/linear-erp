import { erpModulePath } from '@erp/erpPaths';
import type { ErpActionInput, ErpEntityField, ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { callForRecord } from '@erp/components/entityActions';

export const PRODUCT_REF: ErpEntityField = {
  key: 'product_id',
  label: 'Product',
  type: 'ref',
  refEntity: 'Product',
};
export const VARIANT_REF: ErpEntityField = {
  key: 'product_variant_id',
  label: 'Variant',
  type: 'ref',
  refEntity: 'ProductVariant',
};
export const WAREHOUSE_REF: ErpEntityField = {
  key: 'warehouse_id',
  label: 'Warehouse',
  type: 'ref',
  refEntity: 'Warehouse',
};

/** The adjustment reasons the server accepts; each one says which way stock moves. */
export const ADJUSTMENT_TYPES: readonly (ErpFieldOption & { readonly incoming: boolean })[] = [
  { value: 'add', label: 'Add', tone: 'good', incoming: true },
  { value: 'opening', label: 'Opening stock', tone: 'good', incoming: true },
  { value: 'receive', label: 'Received', tone: 'good', incoming: true },
  { value: 'return', label: 'Returned', tone: 'good', incoming: true },
  { value: 'found', label: 'Found', tone: 'good', incoming: true },
  { value: 'remove', label: 'Remove', tone: 'warn', incoming: false },
  { value: 'damaged', label: 'Damaged', tone: 'bad', incoming: false },
  { value: 'lost', label: 'Lost', tone: 'bad', incoming: false },
  { value: 'stolen', label: 'Stolen', tone: 'bad', incoming: false },
  { value: 'expired', label: 'Expired', tone: 'bad', incoming: false },
  { value: 'write_off', label: 'Write off', tone: 'bad', incoming: false },
  { value: 'internal_use', label: 'Internal use', tone: 'warn', incoming: false },
  { value: 'supplier_return', label: 'Returned to supplier', tone: 'warn', incoming: false },
];

/** Reads a stock change touches; every stock screen re-reads after a write. */
const STOCK_PREFIXES = [
  'entity:StockLevel:',
  'entity:StockMovement:',
  'entity:StockAdjustment:',
  'entity:SerialNumber:',
  'entity:Batch:',
] as const;

export function refreshStock(): void {
  for (const prefix of STOCK_PREFIXES) invalidateErpResources(prefix);
}

/**
 * Opens an inventory page from a record action, which gets no navigate handle
 * (React Router follows popstate). The promise never settles: on settling, the
 * table would close the record sheet, and that navigates back over the move.
 */
export function openInventoryPage(pathOf: (id: string) => string) {
  return (record: ErpRecord): Promise<never> => {
    const id = encodeURIComponent(String(record.id ?? ''));
    window.history.pushState({}, '', erpModulePath('inventory', pathOf(id)));
    window.dispatchEvent(new PopStateEvent('popstate'));
    return new Promise<never>(() => undefined);
  };
}

/** A transfer or count command (`shipStockTransfer`…) by its id key; stock screens re-read after it. */
export function stockCommand(fn: string, idKey: string) {
  const call = callForRecord(fn, { idKey });
  return async (record: ErpRecord, input: ErpActionInput) => {
    const result = await call(record, input);
    refreshStock();
    return result;
  };
}
