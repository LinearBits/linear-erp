import { useEffect, useRef, useState } from 'react';
import { ClipboardPlusIcon, ListChecksIcon, ShoppingBasketIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefPicker } from '@erp/components/RefPicker';
import { Timestamp } from '@erp/components/Timestamp';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { countOf, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { OrderWarehouse } from '../components/OrderWarehouse';
import { BackLink, PanelLink, Term } from '../components/parts';
import { errorText, mediumDay } from '../lib/format';
import { chipTone, optionOf, REQUEST_STATUSES } from '../lib/options';
import {
  linesToOrder,
  requestLines,
  type LineChoice,
  type RequestLine,
} from '../lib/purchaseRequest';
import { refreshPurchasing } from '../lib/refresh';

const REQUESTS = erpModulePath('purchasing', 'requests');
const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');
const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';

interface Ordered {
  readonly status: string;
  readonly orders: readonly { readonly id: string; readonly order_number: string }[];
}

interface SubmittedOrder {
  readonly orders: Ordered['orders'];
  readonly indexes: readonly number[];
}

const orderPath = (id: string) =>
  `${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(id)}`;

/** `/erp/purchasing/request?id=…`: what someone asked for, and the orders a buyer makes of it. */
export default function RequestPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (id) return <RequestScreen key={id} id={id} />;
  return (
    <ErpPage size="default" icon={ShoppingBasketIcon} eyebrow="Purchasing" title="Purchase request">
      <Missing
        title="No purchase request chosen"
        hint="Open one from the purchase requests list."
      />
    </ErpPage>
  );
}

function Missing({ title, hint }: { readonly title: string; readonly hint: string }) {
  return (
    <EmptyState
      icon={<ShoppingBasketIcon />}
      title={title}
      hint={hint}
      action={<PanelLink to={REQUESTS}>Purchase requests</PanelLink>}
    />
  );
}

function RequestScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const [submitted, setSubmitted] = useState<SubmittedOrder | null>(null);
  const request = useErpResource(`entity:PurchaseRequest:record:${id}`, (signal) =>
    getEntity('PurchaseRequest', id, signal),
  );
  const row = request.data;
  const lines = row ? requestLines(row) : [];
  const awaitingRefresh = submitted?.indexes.some((index) => !lines[index]?.orderId) ?? false;
  useEffect(() => {
    if (submitted && !awaitingRefresh) setSubmitted(null);
  }, [submitted, awaitingRefresh]);
  if (!row) {
    return (
      <ErpPage
        size="default"
        icon={ShoppingBasketIcon}
        eyebrow="Purchasing"
        title="Purchase request"
      >
        {request.errorStatus === 404 ? (
          <Missing
            title="This purchase request was not found"
            hint="It may have been deleted, or belong to another branch or company."
          />
        ) : request.error ? (
          <LoadFailed
            title="Could not load this purchase request."
            error={request.error}
            onRetry={request.reload}
          />
        ) : (
          <Skeleton ariaLabel="Loading the purchase request" className="h-64" />
        )}
      </ErpPage>
    );
  }
  const status = optionOf(REQUEST_STATUSES, str(row['status']));
  const reason = str(row['decision_reason']);
  const notes = str(row['notes']);
  return (
    <ErpPage
      size="default"
      icon={ShoppingBasketIcon}
      eyebrow="Purchasing · Purchase request"
      title={str(row['request_number']) || 'Purchase request'}
      actions={
        <ButtonLink
          variant="quiet"
          to={`${REQUESTS}?record=${encodeURIComponent(id)}`}
          icon={<ListChecksIcon className="size-3.5" />}
        >
          Request actions
        </ButtonLink>
      }
    >
      <ErpStack>
        <BackLink to={REQUESTS}>Purchase requests</BackLink>
        {request.lastError && (
          <LoadFailed
            title="Could not refresh the request."
            error={request.lastError}
            onRetry={request.reload}
          />
        )}
        {submitted && awaitingRefresh && (
          <div
            role="status"
            className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}
          >
            <span>
              {countOf(submitted.orders.length, 'draft order')} saved. Waiting for the updated
              request.
            </span>
            {can('purchaseorder:view') &&
              submitted.orders.map((order) => (
                <PanelLink key={order.id} to={orderPath(order.id)}>
                  {order.order_number || 'Open order'}
                </PanelLink>
              ))}
            {!request.loading && !request.lastError && (
              <Btn size="xs" variant="quiet" onClick={request.reload}>
                Refresh request
              </Btn>
            )}
          </div>
        )}
        <RecordAutomationBar
          entity="PurchaseRequest"
          recordId={id}
          recordLabel={str(row['request_number'])}
          record={row}
        />
        <ErpSection title="Request" padded>
          <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1')}>
            <Term label="Status">
              <Chip tone={chipTone(status?.tone)} icon={null}>
                {status?.label ?? str(row['status'])}
              </Chip>
            </Term>
            {reason && <Term label="Why declined">{reason}</Term>}
            <OrderWarehouse warehouse={str(row['warehouse_id'])} />
            <Term label="Needed by">{mediumDay(row['needed_by'])}</Term>
            <Term label="Asked">
              <Timestamp value={str(row['created_at'])} show="datetime" />
            </Term>
            {notes && (
              <Term label="Notes">
                <span className="whitespace-pre-line">{notes}</span>
              </Term>
            )}
          </dl>
        </ErpSection>
        <RequestLines
          key={str(row['updated_at'])}
          id={id}
          lines={lines}
          open={row['status'] === 'submitted' && !awaitingRefresh}
          onOrdered={(result) => {
            setSubmitted(result);
            request.reload();
          }}
        />
      </ErpStack>
    </ErpPage>
  );
}

/** The lines; for a buyer, each with its supplier and quantity, ready to order. */
function RequestLines({
  id,
  lines,
  open,
  onOrdered,
}: {
  readonly id: string;
  readonly lines: readonly RequestLine[];
  readonly open: boolean;
  readonly onOrdered: (result: SubmittedOrder) => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const waiting = lines.filter((line) => !line.orderId);
  const buying = open && waiting.length > 0 && can('purchaseorder:create');
  const [choices, setChoices] = useState<ReadonlyMap<number, LineChoice>>(new Map());
  const [bulkSupplier, setBulkSupplier] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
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
    setError(null);
  };
  const submit = async () => {
    if (busy || !buying || selected.length === 0) return;
    if (order.error) {
      setError(order.error);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const result = await callErpFunction<Ordered>('orderPurchaseRequest', {
        purchase_request_id: id,
        lines: order.lines,
      });
      setChoices(new Map());
      refreshPurchasing();
      onOrdered({ orders: result.orders, indexes: order.lines.map((line) => line.line) });
      const [first] = result.orders;
      toast.push(
        result.orders.length === 1 && first
          ? `Draft ${first.order_number} created`
          : `${countOf(result.orders.length, 'draft order')} created`,
        'success',
      );
    } catch (cause) {
      setError(errorText(cause, 'The request was not ordered.'));
    } finally {
      setBusy(false);
    }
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
                selected.length === 0 || (usual.loading && !usual.data && Boolean(order.error))
              }
              icon={<ClipboardPlusIcon className="size-3.5" />}
              onClick={() => void submit()}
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
