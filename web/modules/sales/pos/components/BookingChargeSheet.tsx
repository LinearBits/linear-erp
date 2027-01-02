import { useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import type { CartLine } from '../lib/cart';
import { bookingCartLine, bookingChargeable } from '../lib/bookingCharge';
import { errorText } from '../lib/errors';

/**
 * Charges one of the customer's bookings at the till: the line sells the
 * booking service's product and carries the booking, which the sale then
 * bills once (a completed booking is not billed again on an invoice).
 */
export function BookingChargeSheet({
  customerId,
  inCart,
  onAdd,
  onClose,
}: {
  readonly customerId: string;
  /** Bookings already on a cart line. */
  readonly inCart: ReadonlySet<string>;
  readonly onAdd: (line: CartLine) => void;
  readonly onClose: () => void;
}) {
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const bookings = useErpResource(`pos:bookings-to-charge:${customerId}`, (signal) =>
    listEntities('Appointment', {
      size: 50,
      sort: '-appointment_start',
      filter: { customer_id: customerId },
      signal,
    }),
  );
  const rows = (bookings.data?.items ?? []).filter(
    (row) => bookingChargeable(row) && !inCart.has(String(row.id)),
  );

  const add = async (booking: ErpRecord) => {
    setBusy(String(booking.id));
    setError(null);
    try {
      const service = await getEntity('BookingService', String(booking['service_id'] ?? ''));
      const productId = String(service?.['product_id'] ?? '');
      if (!service || !productId) {
        setError(
          'Its service is not sold as a product. Link the booking service to a product to charge it here, or bill it on an invoice.',
        );
        return;
      }
      const product = await getEntity('Product', productId);
      if (!product) {
        setError('The product of its service was not found.');
        return;
      }
      onAdd(bookingCartLine(booking, service, product));
    } catch (err) {
      setError(errorText(err, 'The booking could not be added.'));
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={busy ? () => undefined : onClose}
      title="Charge a booking"
      subtitle="The till charges its service's product; the booking is billed once"
      footer={
        <Btn variant="quiet" onClick={onClose} disabled={busy !== null}>
          Close
        </Btn>
      }
    >
      <div className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        {bookings.error && (
          <ErpFormError>{errorText(bookings.error, 'The bookings could not load.')}</ErpFormError>
        )}
        {bookings.data && rows.length === 0 && (
          <p className={cn(chromeText.sm, 'text-ink3')}>This customer has no booking to charge.</p>
        )}
        <ul className="flex flex-col divide-y divide-edge">
          {rows.map((row) => (
            <li key={String(row.id)} className="flex items-center justify-between gap-3 py-2">
              <span className="flex min-w-0 flex-col">
                <span className={cn(chromeText.sm, 'font-semibold text-ink')}>
                  {String(row['name'] ?? '') || 'Booking'}
                </span>
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {row['appointment_start'] ? formatDateTime(String(row['appointment_start'])) : ''}
                  {row['status'] ? ` · ${humanize(String(row['status']))}` : ''}
                </span>
              </span>
              <Btn
                size="sm"
                variant="primary"
                loading={busy === String(row.id)}
                disabled={busy !== null}
                onClick={() => void add(row)}
              >
                Add
              </Btn>
            </li>
          ))}
        </ul>
      </div>
    </ErpDialog>
  );
}
