import { pickRecordLabel } from '@erp/kit/entity';
import { RefPicker } from '@erp/components/RefPicker';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { Term } from './parts';

/**
 * The warehouse an order or a request is for: an order's delivery is received
 * there, and what is low there counts it as coming. Changing it sends the
 * order to that warehouse's address.
 */
export function OrderWarehouse({
  warehouse,
  editable = false,
  disabled = false,
  onChange,
}: {
  readonly warehouse: string;
  readonly editable?: boolean;
  readonly disabled?: boolean;
  readonly onChange?: (warehouse: string) => void;
}) {
  const row = useErpResource(
    warehouse && !editable ? `entity:Warehouse:po-record:${warehouse}` : null,
    (signal) => getEntity('Warehouse', warehouse, signal),
  );
  if (!editable && !warehouse) return null;
  return (
    <Term label="For warehouse">
      {editable ? (
        <fieldset disabled={disabled} className="min-w-0">
          <RefPicker
            entity="Warehouse"
            name="warehouse_id"
            label="For warehouse"
            value={warehouse}
            onChange={(next) => onChange?.(next)}
          />
        </fieldset>
      ) : row.data ? (
        pickRecordLabel(row.data)
      ) : (
        '—'
      )}
    </Term>
  );
}
