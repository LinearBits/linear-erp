import { useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { useErpCan } from '@erp/hooks/useErpSession';
import { rawItems, text } from '../lib/documents';
import { errorText } from '../lib/format';
import { orderInvoiceLines } from '../lib/orderInvoicing';
import { linesToShip } from '../lib/shipLines';
import { ShipLineUnits, ShipWarehouse, useShipUnits } from './ShipUnits';

/**
 * Issuing a draft invoice with goods tracked by serial number or batch:
 * choose the units it ships, saved on its lines as it is issued.
 */
export function IssueInvoiceSheet({
  invoice,
  confirm,
  onClose,
  onIssued,
}: {
  readonly invoice: ErpRecord;
  readonly confirm: string | undefined;
  readonly onClose: () => void;
  readonly onIssued: () => void;
}) {
  const [warehouse, setWarehouse] = useState(text(invoice['warehouse_id']));
  const [openedWith, setOpenedWith] = useState(warehouse);
  const [attempted, setAttempted] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const can = useErpCan();
  const orderId = text(invoice['sales_order_id']);
  const order = useErpResource(
    orderId && can('sales_orders:view') ? `entity:SalesOrder:issue:${orderId}` : null,
    (signal) => getEntity('SalesOrder', orderId, signal),
  );
  const waiting = order.loading && !order.data;
  const lines = linesToShip(
    invoice,
    new Map(orderInvoiceLines(order.data ?? {}).map((line) => [line.index, line.delivered])),
  );
  const ship = useShipUnits(lines, warehouse);
  const dirty = warehouse !== openedWith || ship.edited;

  const issue = async () => {
    if (busy || waiting || order.error) return;
    setAttempted(true);
    if (!ship.ready) return;
    setBusy(true);
    setServerError(null);
    try {
      const items = rawItems(invoice['items']).map((item, index) => {
        if (!ship.units.has(index)) return item;
        const {
          serial_numbers: _serials,
          batches: _batches,
          ...line
        } = item as Record<string, unknown>;
        return { ...line, ...ship.payload(index) };
      });
      await updateEntity(
        'Invoice',
        String(invoice.id),
        { items, status: 'sent', ...(warehouse ? { warehouse_id: warehouse } : {}) },
        text(invoice['updated_at']) || undefined,
      );
      onIssued();
    } catch (err) {
      setServerError(errorText(err, 'The invoice was not issued. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      title="Issue invoice"
      subtitle={[text(invoice['invoice_number']), text(invoice['customer_name'])]
        .filter(Boolean)
        .join(' · ')}
      footer={
        <>
          <SheetCancel />
          <Btn
            variant="primary"
            loading={busy}
            disabled={waiting || !!order.error}
            onClick={() => void issue()}
          >
            Issue
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {serverError && <ErpFormError>{serverError}</ErpFormError>}
        {confirm && <p className={cn(chromeText.sm, 'text-ink2')}>{confirm}</p>}
        {order.error && (
          <LoadFailed
            title="Could not load what this order already had delivered."
            error={order.error}
            onRetry={order.reload}
          />
        )}
        {ship.failed}
        {attempted && ship.notReady && <ErpFormError>{ship.notReady}</ErpFormError>}
        {ship.choosing && (
          <ShipWarehouse
            value={warehouse}
            missing={attempted && ship.needsWarehouse}
            onChange={setWarehouse}
            onAutoSelect={(id) => {
              setOpenedWith(id);
              setWarehouse(id);
            }}
          />
        )}
        <ul aria-label="Tracked lines" className="m-0 flex list-none flex-col gap-2 p-0">
          {[...ship.units.values()].map(({ line }) => (
            <li key={line.index} className="rounded-[var(--radius)] border border-edge p-2.5">
              <div className="flex items-baseline justify-between gap-2">
                <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{line.name}</p>
                <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
                  {line.quantity > 0
                    ? `Quantity ${formatQuantity(line.quantity)}`
                    : 'Already delivered'}
                </p>
              </div>
              <ShipLineUnits ship={ship} index={line.index} attempted={attempted} />
            </li>
          ))}
        </ul>
      </div>
    </Sheet>
  );
}
