import { useState } from 'react';
import { Btn, chromeText, cn, Field, Skeleton } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import {
  picksError,
  picksPayload,
  resolvePicks,
  type BatchPick,
  type LinePicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { RefPicker } from '@erp/components/RefPicker';
import {
  sellableLineKey,
  TrackingPicker,
  useSellableTracking,
} from '@erp/components/SellableTracking';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { errorText } from '@erp/components/useEntityTableParams';
import { callErpFunction } from '@erp-platform/api/client';

/** A line of a refused posting whose goods are tracked by serial number or batch. */
export interface RefusedStockLine {
  readonly line: number;
  readonly product_id: string;
  readonly variant_id?: string;
  readonly product_name: string;
  readonly quantity: number;
  readonly tracked_by: 'serial' | 'batch';
  readonly warehouse_id?: string;
  readonly serial_numbers?: readonly string[];
  readonly batches?: readonly BatchPick[];
  /** What the credited invoice shipped, for goods that come back. */
  readonly shipped?: {
    readonly serial_numbers: readonly string[];
    readonly batches: readonly BatchPick[];
  };
}

function shippedOptions(
  line: RefusedStockLine,
  shipped: NonNullable<RefusedStockLine['shipped']>,
): TrackingOptions {
  const serial = line.tracked_by === 'serial';
  return {
    serials: serial ? shipped.serial_numbers : null,
    serialCount: shipped.serial_numbers.length,
    batches: serial
      ? null
      : shipped.batches.map((b) => ({
          batchNumber: b.batch_number,
          expiryDate: '',
          quantity: b.quantity,
        })),
  };
}

function namedPicks(line: RefusedStockLine): LinePicks {
  return {
    serials: line.serial_numbers?.length ? line.serial_numbers : null,
    batches: line.batches?.length
      ? Object.fromEntries(line.batches.map((b) => [b.batch_number, String(b.quantity)]))
      : null,
  };
}

/**
 * Names the serial numbers and batches of an invoice or credit note whose
 * stock did not move, and moves it.
 */
export function RefusedStockUnitsSheet({
  posting,
  onClose,
  onMoved,
}: {
  readonly posting: {
    readonly id: string;
    readonly invoice_number?: string;
    readonly lines?: readonly RefusedStockLine[];
  };
  readonly onClose: () => void;
  readonly onMoved: () => void;
}) {
  const [warehouse, setWarehouse] = useState('');
  const [picked, setPicked] = useState<Readonly<Record<string, LinePicks>>>({});
  const [attempted, setAttempted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const lines = posting.lines ?? [];
  const place = (line: RefusedStockLine) => ({
    productId: line.product_id,
    variantId: line.variant_id ?? '',
    warehouseId: line.warehouse_id || warehouse,
  });
  const sellable = useSellableTracking(lines.filter((line) => !line.shipped).map(place));
  const asksWarehouse = lines.some((line) => !line.warehouse_id);

  const units = lines.map((line) => {
    const options = line.shipped
      ? shippedOptions(line, line.shipped)
      : sellable.data?.get(sellableLineKey(place(line)));
    const key = `${line.line}|${sellableLineKey(place(line))}`;
    const picks = picked[key] ?? namedPicks(line);
    const chosen =
      options && resolvePicks(options, picks, line.quantity, line.shipped ? 'certain' : 'earliest');
    return {
      line,
      key,
      options,
      picks,
      chosen,
      error: options && chosen ? picksError(options, chosen, line.quantity) : null,
    };
  });
  const missingWarehouse = asksWarehouse && !warehouse;
  const ready = !missingWarehouse && units.every((unit) => unit.chosen && !unit.error);

  const move = async () => {
    setAttempted(true);
    if (busy || !ready) return;
    setBusy(true);
    setFailure(null);
    try {
      await callErpFunction('retryRefusedStockPosting', {
        id: posting.id,
        ...(warehouse ? { warehouse_id: warehouse } : {}),
        lines: units.map(({ line, chosen }) => ({
          line: line.line,
          ...(chosen ? picksPayload(chosen) : {}),
        })),
      });
      onMoved();
    } catch (err) {
      setFailure(errorText(err, 'The stock did not move.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={Object.keys(picked).length > 0}
      busy={busy}
      title="Choose units"
      subtitle={posting.invoice_number || 'Invoice'}
      footer={
        <>
          <SheetCancel />
          <Btn variant="primary" loading={busy} onClick={() => void move()}>
            Move stock
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {failure && <ErpFormError>{failure}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          Choose the serial numbers and batches that moved. They are kept on the document.
        </p>
        {asksWarehouse && (
          <Field
            label="Warehouse"
            required
            error={
              attempted && missingWarehouse ? 'Choose the warehouse of these goods.' : undefined
            }
          >
            <RefPicker
              entity="Warehouse"
              name="warehouse_id"
              label="Warehouse"
              filter={{ is_active: true }}
              value={warehouse}
              onChange={(next) => {
                setWarehouse(next);
                setPicked({});
              }}
              allowCreate={false}
              autoSelect="default"
              placeholder="Choose a warehouse"
            />
          </Field>
        )}
        <ul aria-label="Goods to choose" className="m-0 flex list-none flex-col gap-2 p-0">
          {units.map(({ line, key, options, picks, chosen, error }) => (
            <li key={line.line} className="rounded-[var(--radius)] border border-edge p-2.5">
              <div className="flex items-baseline justify-between gap-2">
                <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                  {line.product_name}
                </p>
                <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
                  {`Quantity ${formatQuantity(line.quantity)}`}
                </p>
              </div>
              {options && chosen ? (
                <TrackingPicker
                  name={line.product_name}
                  options={options}
                  quantity={line.quantity}
                  picks={picks}
                  chosen={chosen}
                  error={attempted ? error : null}
                  line={line.shipped ? undefined : place(line)}
                  onChange={(next) => setPicked((current) => ({ ...current, [key]: next }))}
                />
              ) : sellable.error ? (
                <LoadFailed
                  title={`Could not load the serial numbers and batches of ${line.product_name}.`}
                  error={sellable.error}
                  onRetry={sellable.reload}
                />
              ) : place(line).warehouseId ? (
                <Skeleton
                  className="mt-2 h-8"
                  ariaLabel={`Loading the stock of ${line.product_name}`}
                />
              ) : null}
            </li>
          ))}
        </ul>
      </div>
    </Sheet>
  );
}
