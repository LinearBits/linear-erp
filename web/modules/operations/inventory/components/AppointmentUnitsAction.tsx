import { useRef, useState } from 'react';
import { PackageCheckIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import type { RecordActionProps } from '@linearbits/sdk';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { CopyButton } from '@erp/components/CopyButton';
import { Sheet } from '@erp/components/Sheet';
import {
  EMPTY_UNIT_PICK,
  unitPickPayload,
  UnitPickFields,
  type UnitPickSelection,
} from '@erp/components/UnitPickFields';

/**
 * Inventory extension on an unbilled Appointment whose BookingService is sold
 * as a serial- or batch-tracked product: lets staff pick the exact serial or
 * batch (instead of automatic oldest-in-stock / earliest-expiry) when
 * completing or billing the booking.
 */
export default function AppointmentUnitsAction(props: RecordActionProps) {
  const { record } = props;
  return (
    <AppointmentPick
      key={JSON.stringify([props.recordId, record.service_id, record.status])}
      {...props}
    />
  );
}

function AppointmentPick({ record, onChanged }: RecordActionProps) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [selection, setSelection] = useState<UnitPickSelection>(EMPTY_UNIT_PICK);
  const [reviewing, setReviewing] = useState(false);
  const [previous, setPrevious] = useState<UnitPickSelection | null>(null);
  const submitting = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const status = String(record['status'] ?? '');
  const isBilled = Boolean(record['invoice_id'] || record['sale_id']);
  const eligible =
    !isBilled && (status === 'scheduled' || status === 'confirmed' || status === 'completed');
  const serviceId = typeof record['service_id'] === 'string' ? record['service_id'] : '';

  const service = useErpResource(
    eligible && serviceId ? `entity:BookingService:unit-pick:${serviceId}` : null,
    (signal) => getEntity('BookingService', serviceId, signal),
  );
  const productId =
    typeof service.data?.['product_id'] === 'string' ? service.data['product_id'] : '';

  const product = useErpResource(
    eligible && productId ? `entity:Product:tracking:${productId}` : null,
    (signal) => getEntity('Product', productId, signal),
  );
  const tracked =
    product.data?.['track_inventory'] !== false &&
    product.data?.['product_type'] !== 'service' &&
    (product.data?.['track_serial_numbers'] === true || product.data?.['track_batches'] === true);

  if (!eligible || !tracked) return null;

  const isCompleted = status === 'completed';
  const label = isCompleted ? 'Bill with picked unit' : 'Complete & pick unit';

  const picked = Boolean(
    selection.warehouseId || selection.serialNumbers.length || selection.batches.length,
  );
  const summary = [
    `Appointment ${String(record.id)}`,
    isCompleted ? 'Bill completed booking' : 'Complete and bill booking',
    selection.warehouseId ? `Warehouse: ${selection.warehouseId}` : '',
    ...selection.serialNumbers.map((serial) => `Serial: ${serial}`),
    ...selection.batches.map((batch) => `Batch: ${batch.batch_number} × ${batch.quantity}`),
    selection.serialNumbers.length || selection.batches.length ? '' : 'Automatic stock allocation',
  ]
    .filter(Boolean)
    .join('\n');
  const submit = async () => {
    if (!reviewing || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      const fn = isCompleted ? 'billBooking' : 'completeBooking';
      await callErpFunction(fn, {
        id: String(record.id),
        ...unitPickPayload(selection),
      });
      invalidateErpResources(
        'entity:Appointment:',
        'entity:Invoice:',
        'entity:SerialNumber:',
        'entity:Batch:',
      );
      toast.push(
        isCompleted ? 'Booking billed with selected stock' : 'Appointment completed and billed',
        'success',
      );
      setOpen(false);
      onChanged?.();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not bill the booking.');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        size="sm"
        variant="quiet"
        icon={<PackageCheckIcon className="size-3.5" />}
        onClick={() => {
          setSelection(EMPTY_UNIT_PICK);
          setPrevious(null);
          setReviewing(false);
          setError(null);
          setOpen(true);
        }}
      >
        {label}
      </Btn>
      {open && (
        <Sheet
          open
          onClose={() => {
            if (!busy) setOpen(false);
          }}
          title={label}
          subtitle="Pick a specific serial number or batch, or leave blank for automatic selection."
          footer={
            <div className="flex justify-end gap-2">
              <Btn disabled={busy} onClick={() => setOpen(false)}>
                Cancel
              </Btn>
              {reviewing ? (
                <>
                  <Btn disabled={busy} onClick={() => setReviewing(false)}>
                    Edit selection
                  </Btn>
                  <Btn
                    variant="primary"
                    loading={busy}
                    disabled={busy}
                    onClick={() => void submit()}
                  >
                    {isCompleted ? 'Bill booking' : 'Complete & bill'}
                  </Btn>
                </>
              ) : (
                <Btn variant="primary" onClick={() => setReviewing(true)}>
                  Review billing
                </Btn>
              )}
            </div>
          }
        >
          <div className="space-y-3">
            {error && (
              <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
                {error}
              </p>
            )}
            {reviewing ? (
              <div>
                <p className={cn(chromeText.sm, 'whitespace-pre-line')}>{summary}</p>
                <CopyButton value={summary} label="Copy billing summary" />
              </div>
            ) : (
              <>
                <UnitPickFields
                  productId={productId}
                  value={selection}
                  onChange={(next) => {
                    setPrevious(null);
                    setSelection(next);
                  }}
                  disabled={busy}
                />
                {picked && (
                  <Btn
                    onClick={() => {
                      setPrevious(selection);
                      setSelection(EMPTY_UNIT_PICK);
                    }}
                  >
                    Use automatic allocation
                  </Btn>
                )}
                {previous && (
                  <Btn
                    onClick={() => {
                      setSelection(previous);
                      setPrevious(null);
                    }}
                  >
                    Undo reset
                  </Btn>
                )}
              </>
            )}
          </div>
        </Sheet>
      )}
    </>
  );
}
