import type { ErpRecord } from '@erp/kit/entity';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { lastBooking, type LastBooking } from '../lib/billBooking';

export interface BillSupplier {
  readonly name: string;
  readonly taxId: string;
  /** False for a supplier that is exempt or not registered for tax. */
  readonly chargesTax: boolean;
  readonly last: LastBooking;
}

const text = (record: ErpRecord, key: string) => {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
};

/**
 * What a bill needs to know of its supplier: whether they charge tax, and how
 * their last bill was booked. Null while it loads or when it cannot be read;
 * the server applies the supplier's tax treatment either way.
 */
export function useBillSupplier(supplierId: string): BillSupplier | null {
  const supplier = useErpResource<ErpRecord>(
    supplierId ? `entity:Vendor:bill:${supplierId}` : null,
    (signal) => getEntity('Vendor', supplierId, signal),
  );
  const bills = useErpResource(
    supplierId ? `entity:Invoice:last-bill:${supplierId}` : null,
    (signal) =>
      listEntities('Invoice', {
        filter: { invoice_type: 'purchase', supplier_id: supplierId },
        sort: '-invoice_date',
        size: 5,
        fields: ['id', 'status', 'items'],
        signal,
      }),
  );
  if (!supplier.data) return null;
  const treatment = text(supplier.data, 'tax_treatment');
  return {
    name: text(supplier.data, 'name'),
    taxId: text(supplier.data, 'tax_id'),
    chargesTax: treatment === '' || treatment === 'standard',
    last: lastBooking(bills.data?.items ?? []),
  };
}
