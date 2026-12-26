import { useMemo } from 'react';
import { Field, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { formatDate } from '@erp/kit/format';
import { LoadFailed } from './HubParts';
import { RefPicker } from './RefPicker';

export interface SelectedBatch {
  readonly batch_number: string;
  readonly quantity: number;
}

export interface UnitPickSelection {
  readonly warehouseId: string;
  readonly serialNumbers: readonly string[];
  readonly batches: readonly SelectedBatch[];
}

export const EMPTY_UNIT_PICK: UnitPickSelection = {
  warehouseId: '',
  serialNumbers: [],
  batches: [],
};

/** Converts UI unit selection to the optional server `UnitPick` payload fields. */
export function unitPickPayload(selection: UnitPickSelection): Record<string, unknown> {
  return {
    ...(selection.warehouseId ? { warehouse_id: selection.warehouseId } : {}),
    ...(selection.serialNumbers.length > 0 ? { serial_numbers: [...selection.serialNumbers] } : {}),
    ...(selection.batches.length > 0 ? { batches: selection.batches.map((b) => ({ ...b })) } : {}),
  };
}

/**
 * Lets staff choose a warehouse, serial number, or batch for a service or
 * ticket billed as a tracked product. Leaving a picker blank lets the server
 * choose automatically (oldest serial number or earliest-expiring batch).
 */
export function UnitPickFields({
  productId,
  value,
  onChange,
  disabled = false,
}: {
  readonly productId: string | null | undefined;
  readonly value: UnitPickSelection;
  readonly onChange: (next: UnitPickSelection) => void;
  readonly disabled?: boolean | undefined;
}) {
  const cleanProductId = typeof productId === 'string' ? productId.trim() : '';
  const product = useErpResource(
    cleanProductId ? `entity:Product:tracking:${cleanProductId}` : null,
    (signal) => getEntity('Product', cleanProductId, signal),
  );
  const tracksStock =
    product.data?.['track_inventory'] !== false && product.data?.['product_type'] !== 'service';
  const trackSerial = tracksStock && product.data?.['track_serial_numbers'] === true;
  const trackBatch = tracksStock && product.data?.['track_batches'] === true;

  const serialFilter = useMemo(
    () => ({
      product_id: cleanProductId,
      status: 'available',
      ...(value.warehouseId ? { warehouse_id: value.warehouseId } : {}),
    }),
    [cleanProductId, value.warehouseId],
  );
  const serials = useErpResource(
    trackSerial ? `entity:SerialNumber:pick:${cleanProductId}:${value.warehouseId}` : null,
    (signal) =>
      listEntities('SerialNumber', {
        size: 100,
        sort: 'created_at',
        filter: serialFilter,
        fields: ['id', 'serial', 'warehouse_id', 'batch_id', 'created_at'],
        signal,
      }),
  );

  const batches = useErpResource(
    trackBatch ? `entity:Batch:pick:${cleanProductId}` : null,
    (signal) =>
      listEntities('Batch', {
        size: 100,
        sort: 'expiry_date',
        filter: { product_id: cleanProductId, status: 'active' },
        fields: ['id', 'batch_number', 'expiry_date', 'quantity'],
        signal,
      }),
  );

  if (!cleanProductId) return null;
  if (product.error) {
    return (
      <LoadFailed
        quiet
        bare
        title="Could not load product tracking options"
        error={product.error}
        onRetry={product.reload}
      />
    );
  }
  if (!product.data)
    return <Skeleton className="h-10 w-full" ariaLabel="Checking stock tracking" />;
  if (!trackSerial && !trackBatch) return null;

  const serialRows = serials.data?.items ?? [];
  const batchRows = (batches.data?.items ?? []).filter((row) => Number(row['quantity'] ?? 1) > 0);
  const selectedSerial = value.serialNumbers[0] ?? '';
  const selectedBatch = value.batches[0]?.batch_number ?? '';

  return (
    <div className="space-y-3 rounded-lg border border-edge/70 bg-panel2/45 p-3">
      <p className="m-0 text-xs text-ink2">
        This item is tracked in stock. Leave blank to use the oldest serial number or the batch that
        expires first.
      </p>
      <Field label="Warehouse" hint="Optional. Defaults to your company's invoice warehouse.">
        <RefPicker
          entity="Warehouse"
          name="warehouse_id"
          label="Warehouse"
          value={value.warehouseId}
          onChange={(warehouseId) =>
            onChange({ warehouseId, serialNumbers: [], batches: value.batches })
          }
        />
      </Field>
      {trackSerial && (
        <Field label="Serial number">
          {serials.error ? (
            <LoadFailed
              quiet
              bare
              title="Could not load available serial numbers"
              error={serials.error}
              onRetry={serials.reload}
            />
          ) : (
            <select
              className={INPUT_CLS}
              value={selectedSerial}
              disabled={disabled || serials.loading}
              onChange={(e) =>
                onChange({
                  ...value,
                  serialNumbers: e.target.value ? [e.target.value] : [],
                })
              }
            >
              <option value="">Automatic (oldest in stock)</option>
              {serialRows.map((row) => {
                const serial = String(row['serial'] ?? '');
                return (
                  <option key={String(row.id)} value={serial}>
                    {serial}
                  </option>
                );
              })}
            </select>
          )}
        </Field>
      )}
      {trackBatch && (
        <Field label="Batch">
          {batches.error ? (
            <LoadFailed
              quiet
              bare
              title="Could not load available batches"
              error={batches.error}
              onRetry={batches.reload}
            />
          ) : (
            <select
              className={INPUT_CLS}
              value={selectedBatch}
              disabled={disabled || batches.loading}
              onChange={(e) =>
                onChange({
                  ...value,
                  batches: e.target.value ? [{ batch_number: e.target.value, quantity: 1 }] : [],
                })
              }
            >
              <option value="">Automatic (expires first)</option>
              {batchRows.map((row) => {
                const num = String(row['batch_number'] ?? '');
                const expiry =
                  typeof row['expiry_date'] === 'string' && row['expiry_date']
                    ? ` · expires ${formatDate(row['expiry_date'])}`
                    : '';
                return (
                  <option key={String(row.id)} value={num}>
                    {num}
                    {expiry}
                  </option>
                );
              })}
            </select>
          )}
        </Field>
      )}
    </div>
  );
}
