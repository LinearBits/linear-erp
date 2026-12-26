import { useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import type { BillSupplier } from './useBillSupplier';

/**
 * What the chosen supplier means for the bill: that they charge no tax, and
 * that the bill prints a tax number their record is missing.
 */
export function BillSupplierNotes({
  supplierId,
  supplier,
  printedTaxId,
}: {
  readonly supplierId: string;
  readonly supplier: BillSupplier | null;
  readonly printedTaxId?: string | undefined;
}) {
  const can = useErpCan();
  const [failed, setFailed] = useState(false);
  if (!supplier) return null;
  const taxId = printedTaxId?.trim();
  const saveTaxId = async () => {
    setFailed(false);
    try {
      await updateEntity('Vendor', supplierId, { tax_id: taxId });
      invalidateErpResources('entity:Vendor:');
    } catch {
      setFailed(true);
    }
  };
  return (
    <>
      {!supplier.chargesTax && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {supplier.name} charges no tax (see the supplier’s record), so none is added to this bill.
        </p>
      )}
      {taxId && !supplier.taxId && can('vendor:edit') && (
        <div className="flex flex-wrap items-center gap-2">
          <span className={cn(chromeText.sm, 'text-ink3')}>
            The supplier’s record has no tax number. The bill says {taxId}.
          </span>
          <Btn onClick={() => void saveTaxId()}>Save it to the supplier</Btn>
          {failed && (
            <span role="alert" className={cn(chromeText.sm, 'text-bad')}>
              The tax number was not saved.
            </span>
          )}
        </div>
      )}
    </>
  );
}
