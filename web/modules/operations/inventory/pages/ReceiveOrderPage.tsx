import { type RefObject, useCallback, useEffect, useRef, useState } from 'react';
import { PackageCheckIcon, PackageOpenIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { Timestamp } from '@erp/components/Timestamp';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { TextLink } from '../components/links';
import { ReceivedPanel } from '../components/ReceivedPanel';
import { RECEIVABLE_STATUSES } from '../lib/receive';
import { OrderLines, type ReceiveResult } from './ReceiveOrderLines';

const ORDER_FIELDS = [
  'id',
  'order_number',
  'supplier_id',
  'warehouse_id',
  'status',
  'expected_at',
  'subtotal',
  'discount_total',
  'tax_total',
  'total',
  'currency',
];

const STATUS_LABEL: Record<string, string> = {
  approved: 'Approved',
  sent: 'Sent',
  partially_received: 'Partially received',
  received: 'Received',
  closed: 'Closed',
};

/**
 * `/erp/inventory/receive?order=<id>`: goods arriving against an approved
 * purchase order (receiving `receivePurchaseOrder`): one goods receipt, the
 * stock at the order's line costs, and a draft supplier bill.
 */
export default function ReceiveOrderPage() {
  const companyId = useErpCompanyId();
  const [orderId, setOrderId] = useQueryParam('order', '');
  const focusAfterReceipt = useRef(false);
  return (
    <ReceiveOrder
      key={JSON.stringify([companyId, orderId])}
      orderId={orderId}
      focusAfterReceipt={focusAfterReceipt}
      onPick={setOrderId}
    />
  );
}

function ReceiveOrder({
  orderId,
  focusAfterReceipt,
  onPick,
}: {
  readonly orderId: string;
  readonly focusAfterReceipt: RefObject<boolean>;
  readonly onPick: (id: string) => void;
}) {
  const can = useErpCan();
  const [result, setResult] = useState<ReceiveResult | null>(null);
  const [saving, setSaving] = useState(false);
  const orderSelect = useRef<HTMLSelectElement>(null);
  useEffect(() => {
    if (result || saving || !focusAfterReceipt.current) return;
    focusAfterReceipt.current = false;
    orderSelect.current?.focus();
  }, [focusAfterReceipt, result, saving]);
  const [draftDirty, setDraftDirty] = useState(false);
  const onDirtyChange = useCallback((dirty: boolean) => setDraftDirty(dirty), []);
  const { guard, prompt } = useUnsavedChanges(draftDirty && !result, {
    title: 'Switch orders?',
    body: 'What you entered for this order has not been received.',
  });

  const orders = useReviewResource('entity:PurchaseOrder:receivable', (signal) =>
    listEntities('PurchaseOrder', {
      size: 100,
      sort: '-issued_at',
      filter: { status: { $in: [...RECEIVABLE_STATUSES] } },
      fields: ORDER_FIELDS,
      signal,
    }),
  );
  const order = useReviewResource(
    orderId ? `entity:PurchaseOrder:one:${orderId}` : null,
    async (signal) => {
      const page = await listEntities('PurchaseOrder', {
        size: 1,
        filter: { id: orderId },
        fields: ORDER_FIELDS,
        signal,
      });
      return page.items.find((item) => String(item.id) === orderId) ?? null;
    },
  );
  const supplierIds = [
    ...new Set((orders.data?.items ?? []).map((o) => str(o['supplier_id'])).filter(Boolean)),
  ].sort();
  const suppliers = useReviewResource(
    supplierIds.length ? `entity:Vendor:labels:${supplierIds.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Vendor', supplierIds, signal, labelFields('Vendor'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );

  const pick = (id: string) => {
    if (!saving) onPick(id);
  };

  const current = String(order.data?.id) === orderId ? order.data : null;
  const orderError = order.lastError || order.error;
  const status = result?.purchase_order_status || str(current?.['status']);
  const receivable = (RECEIVABLE_STATUSES as readonly string[]).includes(status);
  const supplierName = suppliers.data?.get(str(current?.['supplier_id']));

  return (
    <ErpPage
      size="default"
      icon={PackageOpenIcon}
      eyebrow="Inventory"
      title="Receive a purchase order"
      description="Count in what arrived against an approved order. Receiving posts the goods receipt and updates stock at the order’s prices."
      actions={<RecordAutomationBar entity="GoodsReceipt" />}
    >
      <ErpStack className="max-w-4xl">
        <ErpSection title="Order" padded collapsible={false}>
          <ErpStack tight>
            {orders.error && !orders.data && (
              <InlineLoadFailed
                what="open orders"
                error={orders.error}
                onRetry={orders.reload}
                retryLabel="Retry"
              />
            )}
            <Field label="Purchase order" required>
              <select
                ref={orderSelect}
                disabled={saving}
                className={INPUT_CLS}
                value={orderId}
                onChange={(e) => {
                  const next = e.target.value;
                  guard(() => pick(next));
                }}
              >
                <option value="">
                  {orders.loading && !orders.data
                    ? 'Loading orders…'
                    : 'Choose an order to receive…'}
                </option>
                {current && !orders.data?.items.some((o) => o.id === orderId) && (
                  <option value={orderId}>{str(current['order_number']) || 'This order'}</option>
                )}
                {(orders.data?.items ?? []).map((o) => (
                  <option key={String(o.id)} value={String(o.id)}>
                    {[
                      str(o['order_number']) || 'Order',
                      suppliers.data?.get(str(o['supplier_id'])),
                      STATUS_LABEL[str(o['status'])],
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </option>
                ))}
              </select>
            </Field>
            {orders.data && orders.data.items.length === 0 && !orderId && (
              <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 text-ink3')}>
                No order is waiting for goods. Orders can be received once they are approved.
                {can('purchaseorder:view') && (
                  <TextLink to={erpModulePath('purchasing', 'orders')}>Purchase orders</TextLink>
                )}
              </p>
            )}
            {orderError && current && (
              <InlineLoadFailed
                what="the order"
                error={orderError}
                onRetry={order.reload}
                retryLabel="Retry"
              />
            )}
            {current && (
              <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
                <Chip tone={receivable ? 'accent' : 'default'} icon={null}>
                  {STATUS_LABEL[status] ?? (status || 'Draft')}
                </Chip>
                {supplierName && <span>{supplierName}</span>}
                {str(current['expected_at']) && (
                  <span>
                    Expected <Timestamp value={str(current['expected_at'])} show="day" />
                  </span>
                )}
              </p>
            )}
          </ErpStack>
        </ErpSection>

        {result ? (
          <ReceivedPanel
            message={`${result.receipt_number || 'Goods receipt'} posted${result.purchase_order_status ? `; the order is now ${(STATUS_LABEL[result.purchase_order_status] ?? result.purchase_order_status).toLowerCase()}` : ''}.`}
            receiptId={result.receipt_id}
            billId={result.bill_id}
            warnings={result.warnings}
            againLabel={receivable ? 'Receive more on this order' : 'Choose another order'}
            onAgain={() => {
              focusAfterReceipt.current = true;
              if (receivable) setResult(null);
              else pick('');
            }}
          />
        ) : orderError && !current ? (
          <LoadFailed title="Could not load the order" error={orderError} onRetry={order.reload} />
        ) : orderId && !current && order.loading ? (
          <Skeleton className="h-40" ariaLabel="Loading the order" />
        ) : orderId && order.data !== undefined && !current ? (
          <EmptyState
            title="This order was not found"
            hint="It may have been deleted, or belong to another company."
            action={
              <Btn variant="quiet" onClick={() => pick('')}>
                Choose another order
              </Btn>
            }
          />
        ) : current && !receivable ? (
          <EmptyState
            icon={<PackageCheckIcon />}
            title={
              status === 'received' || status === 'closed'
                ? 'This order is complete'
                : 'This order is not ready to receive'
            }
            hint={
              status === 'received' || status === 'closed'
                ? 'Nothing more is expected on it.'
                : 'An order can be received once it is approved.'
            }
          />
        ) : current ? (
          <OrderLines
            key={orderId}
            order={current}
            onDone={setResult}
            onDirtyChange={onDirtyChange}
            onSavingChange={setSaving}
            orderReady={!order.loading && !orderError && can('purchaseorder:receive')}
          />
        ) : null}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
