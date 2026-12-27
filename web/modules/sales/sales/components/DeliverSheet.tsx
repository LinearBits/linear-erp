import { useEffect, useRef, useState } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  deliverableLines,
  deliveryRequestHeader,
  deliveryRequestLines,
  fulfilmentKey,
  loadFulfilment,
  startQuantities,
  type DeliveryDraft,
} from '../lib/deliveries';
import { text } from '../lib/documents';
import { errorText } from '../lib/format';
import { checkPartDraft } from '../lib/orderInvoicing';
import { DeliverLines } from './DeliverLines';
import { ShipWarehouse, useShipUnits } from './ShipUnits';

export interface SavedDelivery {
  readonly delivery_id: string;
  readonly delivery_number: string;
  readonly status: string;
}

/**
 * Sending part or all of a sales order: quantities, units and warehouse, where
 * it goes and who carries it. It is kept as a pick list, or its goods leave
 * stock at once. With `delivery` it changes that one: all of a pick list, only
 * the address, carrier and notes of one already sent.
 */
export function DeliverSheet({
  orderId,
  subtitle,
  delivery,
  canSend,
  onClose,
  onSaved,
}: {
  readonly orderId: string;
  readonly subtitle: string;
  readonly delivery?: ErpRecord | undefined;
  readonly canSend: boolean;
  readonly onClose: () => void;
  readonly onSaved: (saved: SavedDelivery) => void;
}) {
  const [newId] = useState(() => crypto.randomUUID());
  const formRef = useRef<HTMLFormElement>(null);
  const goodsOpen = !delivery || text(delivery['status']) === 'draft';
  const [warehouse, setWarehouse] = useState<string | null>(
    delivery ? text(delivery['warehouse_id']) || null : null,
  );
  const [edited, setEdited] = useState<Record<number, string> | null>(null);
  const [draft, setDraft] = useState<Omit<DeliveryDraft, 'warehouseId'>>({
    shipTo: text(delivery?.['ship_to']),
    deliveryZone: text(delivery?.['delivery_zone']),
    carrier: text(delivery?.['carrier']),
    trackingNumber: text(delivery?.['tracking_number']),
    notes: text(delivery?.['notes']),
  });
  const [touched, setTouched] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState<'save' | 'send' | null>(null);
  const { guard, prompt } = useUnsavedChanges(busy === null && (touched || edited !== null), {
    body: 'This delivery has not been saved.',
  });

  const read = useErpResource(
    goodsOpen ? fulfilmentKey(orderId, warehouse ?? '') : null,
    (signal) => loadFulfilment(orderId, warehouse ?? '', signal),
    { keepPrevious: `sales:fulfilment:${orderId}` },
  );
  const lines = read.data ? deliverableLines(read.data, delivery) : [];
  const warehouseId = warehouse ?? read.data?.warehouse_id ?? '';
  const quantities = edited ?? startQuantities(lines, !!delivery);
  const ship = useShipUnits(
    lines.map((line) => ({
      ...line,
      quantity: Number((quantities[line.index] ?? '').trim()) || 0,
    })),
    warehouseId,
  );
  const check = checkPartDraft(lines, quantities, 'deliver');
  const stocked = lines.some((line) => line.stocked);
  const nothingLeft = goodsOpen && !!read.data && lines.length === 0;
  const attempted = attempt > 0;

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);

  const set = (patch: Partial<typeof draft>) => {
    setDraft({ ...draft, ...patch });
    setTouched(true);
    setServerError(null);
  };

  const submit = async (send: boolean) => {
    if (busy) return;
    const goodsWrong =
      goodsOpen && (!!check.formError || Object.keys(check.lineErrors).length > 0 || read.previous);
    if (goodsWrong || (send && !ship.ready)) {
      setAttempt((n) => n + 1);
      return;
    }
    setBusy(send ? 'send' : 'save');
    setServerError(null);
    const { warehouse_id, ship_to, ...rest } = deliveryRequestHeader({ ...draft, warehouseId });
    const goods = goodsOpen
      ? {
          warehouse_id,
          lines: deliveryRequestLines(lines, quantities, (index) =>
            send || !ship.units.get(index)?.error ? ship.payload(index) : {},
          ),
        }
      : {};
    try {
      let saved: SavedDelivery;
      if (delivery) {
        saved = await callErpFunction<SavedDelivery>('updateSalesDelivery', {
          delivery_id: delivery.id,
          ...goods,
          ship_to,
          ...rest,
        });
        if (send)
          saved = await callErpFunction<SavedDelivery>('dispatchSalesDelivery', {
            delivery_id: delivery.id,
          });
      } else {
        saved = await callErpFunction<SavedDelivery>('createSalesDelivery', {
          id: newId,
          sales_order_id: orderId,
          ...goods,
          ...(ship_to ? { ship_to } : {}),
          ...rest,
          dispatch_now: send,
        });
      }
      onSaved(saved);
    } catch (err) {
      setServerError(errorText(err, 'The delivery was not saved. Try again.'));
      setAttempt((n) => n + 1);
    } finally {
      setBusy(null);
    }
  };

  const close = () => {
    if (!busy) guard(onClose);
  };
  const ready = !goodsOpen || (!!read.data && !nothingLeft);

  return (
    <>
      <Sheet
        open
        onClose={close}
        title={!delivery ? 'Deliver goods' : goodsOpen ? 'Change pick list' : 'Change delivery'}
        subtitle={subtitle}
        footer={
          <>
            <Btn variant="quiet" disabled={busy !== null} onClick={close}>
              Cancel
            </Btn>
            <Btn
              variant={goodsOpen && canSend ? 'ghost' : 'primary'}
              loading={busy === 'save'}
              disabled={!ready || busy === 'send'}
              onClick={() => void submit(false)}
            >
              {goodsOpen && !delivery ? 'Save pick list' : 'Save'}
            </Btn>
            {goodsOpen && canSend && (
              <Btn
                variant="primary"
                loading={busy === 'send'}
                disabled={!ready || busy === 'save'}
                onClick={() => void submit(true)}
              >
                Send now
              </Btn>
            )}
          </>
        }
      >
        {goodsOpen && !read.data ? (
          read.error ? (
            <LoadFailed
              title="Could not load what this order has left to deliver."
              error={read.error}
              onRetry={read.reload}
            />
          ) : (
            <div role="status" aria-label="Loading the order" className="flex flex-col gap-2">
              <Skeleton className="h-20 w-full" />
              <Skeleton className="h-20 w-full" />
            </div>
          )
        ) : nothingLeft ? (
          <p className={cn(chromeText.sm, 'text-ink')}>
            Everything on this order is delivered or already on a pick list.
          </p>
        ) : (
          <form
            ref={formRef}
            noValidate
            onSubmit={(event) => event.preventDefault()}
            className="flex flex-col gap-3"
          >
            {serverError && <ErpFormError>{serverError}</ErpFormError>}
            {goodsOpen && (
              <>
                {attempted && check.formError && <ErpFormError>{check.formError}</ErpFormError>}
                <p className={cn(chromeText.sm, 'text-ink2')}>
                  {`Lower a quantity to leave it for a later delivery. ${
                    canSend
                      ? 'A pick list keeps the goods in stock until it is sent.'
                      : 'The goods leave stock when the pick list is sent.'
                  }`}
                </p>
                {ship.failed}
                {attempted && ship.notReady && <ErpFormError>{ship.notReady}</ErpFormError>}
                {stocked && (
                  <ShipWarehouse
                    value={warehouseId}
                    missing={attempted && ship.needsWarehouse}
                    hint="Where the goods leave from."
                    onChange={(id) => {
                      setWarehouse(id);
                      setTouched(true);
                      setServerError(null);
                    }}
                    onAutoSelect={setWarehouse}
                  />
                )}
                <DeliverLines
                  lines={lines}
                  quantities={quantities}
                  errors={check.lineErrors}
                  inStock={
                    read.previous
                      ? null
                      : new Map(lines.map((line) => [line.index, line.inStock] as const))
                  }
                  ship={ship}
                  attempted={attempted}
                  onChange={(index, value) => {
                    setEdited({ ...quantities, [index]: value });
                    setServerError(null);
                  }}
                />
              </>
            )}
            <Field
              label="Deliver to"
              dense
              hint={delivery ? undefined : 'Leave blank for the address on the customer.'}
            >
              <TextArea
                placeholder="Rear entrance, 12 Harbor Street"
                rows={3}
                value={draft.shipTo}
                onChange={(e) => set({ shipTo: e.target.value })}
              />
            </Field>
            <div className="grid gap-3 sm:grid-cols-3">
              <Field label="Delivery zone" dense>
                <TextInput
                  placeholder="Downtown"
                  value={draft.deliveryZone}
                  onChange={(e) => set({ deliveryZone: e.target.value })}
                />
              </Field>
              <Field label="Carrier" dense>
                <TextInput
                  placeholder="DHL"
                  value={draft.carrier}
                  onChange={(e) => set({ carrier: e.target.value })}
                />
              </Field>
              <Field label="Tracking number" dense>
                <TextInput
                  placeholder="JD014600003RS"
                  autoComplete="off"
                  value={draft.trackingNumber}
                  onChange={(e) => set({ trackingNumber: e.target.value })}
                />
              </Field>
            </div>
            <Field label="Notes" dense hint="Printed on the pick list and the delivery note.">
              <TextArea
                placeholder="Left with the front desk, signed by Sam."
                rows={2}
                value={draft.notes}
                onChange={(e) => set({ notes: e.target.value })}
              />
            </Field>
          </form>
        )}
      </Sheet>
      {prompt}
    </>
  );
}
