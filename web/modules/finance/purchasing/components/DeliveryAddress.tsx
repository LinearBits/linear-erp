import { Btn, Field, TextArea } from '@linearbits/sdk/ui';
import { str } from '@erp/kit/supplyStock';
import { useErpCan } from '@erp/hooks/useErpSession';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { warehouseAddress } from '../lib/deliveryAddress';

/**
 * Where the supplier delivers, printed on the order and in its email. Blank
 * is the company's own address; the warehouses that have one are a press away.
 */
export function DeliveryAddress({
  value,
  onChange,
}: {
  readonly value: string;
  readonly onChange: (value: string) => void;
}) {
  const can = useErpCan();
  const warehouses = useErpResource(
    can('warehouse:view') ? 'entity:Warehouse:delivery-addresses' : null,
    (signal) =>
      listEntities('Warehouse', {
        size: 20,
        sort: 'name',
        filter: { is_active: true },
        fields: ['id', 'name', 'address', 'city', 'state', 'postal_code', 'country'],
        signal,
      }),
  );
  const choices = (warehouses.data?.items ?? [])
    .map((row) => ({ id: String(row.id), name: str(row['name']), address: warehouseAddress(row) }))
    .filter((choice) => choice.address);
  return (
    <div className="flex flex-col gap-1.5">
      <Field label="Delivery address" hint="Leave empty to deliver to your company address.">
        <TextArea
          name="delivery_address"
          rows={2}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      </Field>
      {choices.length > 0 && (
        <div
          role="group"
          className="flex flex-wrap items-center gap-1"
          aria-label="Your warehouses"
        >
          {choices.map((choice) => (
            <Btn
              key={choice.id}
              type="button"
              size="xs"
              aria-pressed={value === choice.address}
              onClick={() => onChange(choice.address)}
            >
              {choice.name}
            </Btn>
          ))}
        </div>
      )}
    </div>
  );
}
