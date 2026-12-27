import { Btn, Field, TextArea } from '@linearbits/sdk/ui';
import { str } from '@erp/kit/supplyStock';
import { RefPicker } from '@erp/components/RefPicker';
import { useErpCan } from '@erp/hooks/useErpSession';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { warehouseAddress } from '../lib/deliveryAddress';

/** Where an order goes: one of the warehouses, an address, or neither (the company's own). */
export interface DeliverTo {
  readonly warehouse: string;
  readonly address: string;
  /** The address is the warehouse's own: the server writes it in full. */
  readonly own: boolean;
}

export const COMPANY_ADDRESS: DeliverTo = { warehouse: '', address: '', own: false };

/** What the order is sent with. */
export function deliverToValues({ warehouse, address, own }: DeliverTo): Record<string, unknown> {
  return {
    ...(warehouse ? { warehouse_id: warehouse } : {}),
    ...(address.trim() && !own ? { shipping_address: { address: address.trim() } } : {}),
  };
}

const SHOWN = 20;

/**
 * The warehouse the goods are for, a press away, and where the supplier
 * delivers, printed on the order and in its email. The warehouse is where the
 * delivery is received; its address is filled in. Blank is the company's own.
 */
export function DeliveryAddress({
  value,
  onChange,
}: {
  readonly value: DeliverTo;
  readonly onChange: (value: DeliverTo) => void;
}) {
  const can = useErpCan();
  const warehouses = useErpResource(
    can('warehouse:view') ? 'entity:Warehouse:delivery-addresses' : null,
    (signal) =>
      listEntities('Warehouse', {
        size: SHOWN,
        sort: 'name',
        filter: { is_active: true },
        fields: ['id', 'name', 'address', 'city', 'state', 'postal_code', 'country'],
        signal,
      }),
  );
  const choices = (warehouses.data?.items ?? []).map((row) => ({
    id: String(row.id),
    name: str(row['name']) || 'Warehouse',
    address: str(row['address']) ? warehouseAddress(row) : '',
  }));
  const choose = (id: string) => {
    const own = choices.find((choice) => choice.id === id)?.address ?? '';
    onChange({
      warehouse: id,
      address: own || (value.own ? '' : value.address),
      own: own !== '',
    });
  };
  return (
    <div className="flex flex-col gap-1.5">
      {warehouses.error && (
        <div role="status" className="flex items-center gap-2 text-xs text-danger">
          <span>Could not load warehouses.</span>
          <Btn type="button" size="xs" variant="quiet" onClick={() => warehouses.reload()}>
            Retry
          </Btn>
        </div>
      )}
      {choices.length > 0 && (
        <div
          role="group"
          className="flex flex-wrap items-center gap-1"
          aria-label="Deliver to a warehouse"
        >
          {choices.map((choice) => (
            <Btn
              key={choice.id}
              type="button"
              size="xs"
              aria-pressed={value.warehouse === choice.id}
              onClick={() => choose(value.warehouse === choice.id ? '' : choice.id)}
            >
              {choice.name}
            </Btn>
          ))}
        </div>
      )}
      {warehouses.data?.hasMore && (
        <Field label="Another warehouse">
          <RefPicker
            entity="Warehouse"
            name="warehouse_id"
            label="Another warehouse"
            value={value.warehouse}
            onChange={choose}
          />
        </Field>
      )}
      <Field
        label="Delivery address"
        hint={
          value.warehouse
            ? 'Leave empty to use the warehouse’s own address.'
            : 'Leave empty to deliver to your company address.'
        }
      >
        <TextArea
          placeholder="12 Harbor Street, receiving dock at the back"
          name="delivery_address"
          rows={2}
          value={value.address}
          onChange={(event) => onChange({ ...value, address: event.target.value, own: false })}
        />
      </Field>
    </div>
  );
}
