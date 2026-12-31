import { useRef, useState } from 'react';
import { ClipboardPlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useFocusRescue } from '@erp/components/focusRescue';
import { useErpCan } from '@erp/hooks/useErpSession';
import { countOf, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  linesToOrder,
  type LineChoice,
  type OrderLine,
  type RequestLine,
} from '../lib/purchaseRequest';
import { orderPath } from './OrderCard';
import { PanelLink } from './parts';

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');
const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';

/** The lines; for a buyer, each with its supplier and quantity, ready to order. */
export function RequestLines({
  lines,
  open,
  busy,
  error,
  onError,
  onOrder,
}: {
  readonly lines: readonly RequestLine[];
  readonly open: boolean;
  readonly busy: boolean;
  readonly error: string | null;
  readonly onError: (message: string | null) => void;
  readonly onOrder: (lines: readonly OrderLine[]) => void;
}) {
  const can = useErpCan();
  const waiting = lines.filter((line) => !line.orderId);
  const buying = open && waiting.length > 0 && can('purchaseorder:create');
  const [choices, setChoices] = useState<ReadonlyMap<number, LineChoice>>(new Map());
  const [bulkSupplier, setBulkSupplier] = useState('');
  const footerRef = useRef<HTMLDivElement>(null);
  const headRef = useRef<HTMLTableCellElement>(null);
  useFocusRescue(footerRef, { fallback: headRef });
  useUnsavedChanges(buying && choices.size > 0);
  const productIds = [...new Set(waiting.map((line) => line.productId))].sort();
  const usual = useErpResource(
    buying ? `entity:Product:request-suppliers:${productIds.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Product', productIds, signal, ['id', 'supplier_id']);
      return new Map(rows.map((row) => [String(row.id), str(row['supplier_id'])]));
    },
  );
  const usualSupplier = (productId: string) => usual.data?.get(productId) ?? '';
  const order = linesToOrder(lines, choices, usualSupplier);
  const suppliers = new Set(order.lines.map((line) => line.supplier_id)).size;
  const selected = waiting.filter((line) => !choices.get(line.index)?.skip);
  const chooseLines = (target: readonly RequestLine[], patch: LineChoice) => {
    setChoices((current) => {
      const next = new Map(current);
      for (const line of target) next.set(line.index, { ...current.get(line.index), ...patch });
      return next;
    });
    onError(null);
  };
  const submit = () => {
    if (busy || !buying || selected.length === 0) return;
    if (order.error) {
      onError(order.error);
      return;
    }
    onOrder(order.lines);
  };
  return (
    <ErpSection
      title="What is needed"
      count={lines.length}
      collapsible={false}
      description={
        buying
          ? 'One draft order is made for each supplier, rounded up to the packs it sells.'
          : undefined
      }
    >
      {buying && (
        <fieldset disabled={busy} className={cn(PAD, 'flex min-w-0 flex-wrap items-center gap-2')}>
          <Btn
            size="xs"
            variant="quiet"
            disabled={selected.length === waiting.length}
            onClick={() => chooseLines(waiting, { skip: false })}
          >
            Select all waiting
          </Btn>
          <Btn
            size="xs"
            variant="quiet"
            disabled={!selected.length}
            onClick={() => chooseLines(waiting, { skip: true })}
          >
            Clear selection
          </Btn>
          <div className="min-w-48 flex-1">
            <RefPicker
              entity="Vendor"
              name="bulk-supplier"
              label="Supplier for selected lines"
              filter={{ status: 'active' }}
              value={bulkSupplier}
              onChange={setBulkSupplier}
            />
          </div>
          <Btn
            size="xs"
            disabled={!bulkSupplier || !selected.length}
            onClick={() => chooseLines(selected, { supplier: bulkSupplier })}
          >
            Apply to selected
          </Btn>
        </fieldset>
      )}
      <div className="overflow-x-auto">
        <table className="w-full border-collapse">
          <caption className="sr-only">Requested items</caption>
          <thead>
            <tr className="border-b border-edge bg-panel2">
              {buying && (
                <th scope="col" className={cn(CELL, 'w-8')}>
                  <span className="sr-only">Order</span>
                </th>
              )}
              <th ref={headRef} tabIndex={-1} scope="col" className={cn(HEAD, 'text-start')}>
                Item
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Asked for
              </th>
              {buying && (
                <>
                  <th scope="col" className={cn(HEAD, 'w-28 erp-num')}>
                    Order
                  </th>
                  <th scope="col" className={cn(HEAD, 'min-w-48 text-start')}>
                    From
                  </th>
                </>
              )}
              <th scope="col" className={cn(HEAD, 'text-start')}>
                On order
              </th>
            </tr>
          </thead>
          <tbody>
            {lines.map((line) => {
              const choice = choices.get(line.index);
              const label = line.description;
              const on = !line.orderId && !choice?.skip;
              return (
                <tr
                  key={line.index}
                  className={cn(
                    'border-b border-edge last:border-b-0',
                    buying && !on && 'opacity-60',
                  )}
                >
                  {buying && (
                    <td className={CELL}>
                      <input
                        type="checkbox"
                        aria-label={`Order ${label}`}
                        className="size-4 accent-[var(--accent)]"
                        checked={on}
                        disabled={busy || line.orderId !== ''}
                        onChange={(e) => chooseLines([line], { skip: !e.target.checked })}
                      />
                    </td>
                  )}
                  <th
                    scope="row"
                    className={cn(chromeText.sm, CELL, 'text-start font-normal text-ink')}
                  >
                    {label}
                  </th>
                  <td className={cn(chromeText.sm, CELL, 'erp-num text-ink')}>
                    {formatQuantity(line.quantity)}
                  </td>
                  {buying && (
                    <>
                      <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
                        {!line.orderId && (
                          <input
                            type="number"
                            min={0.0001}
                            max={9999999999.9999}
                            step={0.0001}
                            inputMode="decimal"
                            aria-label={`Quantity of ${label}`}
                            className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
                            value={choice?.quantity ?? String(line.quantity)}
                            disabled={!on || busy}
                            onChange={(e) => chooseLines([line], { quantity: e.target.value })}
                          />
                        )}
                      </td>
                      <td className="px-[var(--erp-cell-x,0.625rem)] py-1">
                        {!line.orderId && (
                          <fieldset disabled={!on || busy} className="min-w-0">
                            <RefPicker
                              entity="Vendor"
                              name={`supplier-${line.index}`}
                              label={`Supplier of ${label}`}
                              filter={{ status: 'active' }}
                              value={choice?.supplier ?? usualSupplier(line.productId)}
                              onChange={(supplier) => chooseLines([line], { supplier })}
                            />
                          </fieldset>
                        )}
                      </td>
                    </>
                  )}
                  <td className={cn(chromeText.sm, CELL, 'text-ink')}>
                    {line.orderId ? (
                      can('purchaseorder:view') ? (
                        <PanelLink to={orderPath(line.orderId)}>
                          {line.orderNumber || 'Order'}
                        </PanelLink>
                      ) : (
                        line.orderNumber || 'Yes'
                      )
                    ) : (
                      <span className="text-ink3">—</span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {error && (
        <div className={PAD}>
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      <div
        ref={footerRef}
        className={cn(PAD, 'flex flex-wrap items-center gap-2 border-t border-edge empty:hidden')}
      >
        {buying && (
          <>
            <span className={cn(chromeText.xs, 'me-auto text-ink3 tabular-nums')}>
              {order.error ??
                `${countOf(order.lines.length, 'line')} from ${countOf(suppliers, 'supplier')}`}
            </span>
            <Btn
              variant="primary"
              size="sm"
              className="min-h-8"
              loading={busy}
              disabled={
                busy ||
                selected.length === 0 ||
                (usual.loading && !usual.data && Boolean(order.error))
              }
              icon={<ClipboardPlusIcon className="size-3.5" />}
              onClick={submit}
            >
              {suppliers > 1 ? `Draft ${suppliers} orders` : 'Draft purchase order'}
            </Btn>
          </>
        )}
      </div>
      {buying && usual.error && !usual.data && (
        <div className={PAD}>
          <ErpFormError>{usual.error} Choose suppliers manually or try again.</ErpFormError>
          <Btn size="xs" onClick={usual.reload}>
            Try again
          </Btn>
        </div>
      )}
    </ErpSection>
  );
}
