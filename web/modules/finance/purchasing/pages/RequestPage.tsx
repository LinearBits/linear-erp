import { useEffect, useRef, useState } from 'react';
import { ListChecksIcon, ShoppingBasketIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { Timestamp } from '@erp/components/Timestamp';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { countOf } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { orderPath } from '../components/OrderCard';
import { OrderWarehouse } from '../components/OrderWarehouse';
import { RequestLines } from '../components/RequestLines';
import { BackLink, PanelLink, Term } from '../components/parts';
import { errorText, mediumDay } from '../lib/format';
import { chipTone, optionOf, REQUEST_STATUSES } from '../lib/options';
import { requestLines, type OrderLine } from '../lib/purchaseRequest';
import { refreshPurchasing } from '../lib/refresh';

const REQUESTS = erpModulePath('purchasing', 'requests');
interface Ordered {
  readonly status: string;
  readonly orders: readonly { readonly id: string; readonly order_number: string }[];
}

interface SubmittedOrder {
  readonly orders: Ordered['orders'];
  readonly indexes: readonly number[];
}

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
  const toast = useToast();
  const submitting = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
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
  const submit = async (orderLines: readonly OrderLine[]) => {
    if (submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      const result = await callErpFunction<Ordered>('orderPurchaseRequest', {
        purchase_request_id: id,
        lines: orderLines,
      });
      setSubmitted({ orders: result.orders, indexes: orderLines.map((line) => line.line) });
      refreshPurchasing();
      const [first] = result.orders;
      toast.push(
        result.orders.length === 1 && first?.order_number
          ? `Draft ${first.order_number} saved`
          : `${countOf(result.orders.length, 'draft order')} saved`,
        'success',
      );
    } catch (cause) {
      setError(errorText(cause, 'The request was not ordered.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };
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
          key={JSON.stringify([row['warehouse_id'], row['status'], lines])}
          lines={lines}
          open={row['status'] === 'submitted' && !awaitingRefresh}
          busy={busy}
          error={error}
          onError={setError}
          onOrder={(orderLines) => void submit(orderLines)}
        />
      </ErpStack>
    </ErpPage>
  );
}
