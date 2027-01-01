import { useMemo, useRef, useState } from 'react';
import {
  ClipboardListIcon,
  FilePlus2Icon,
  PlusIcon,
  RefreshCcwIcon,
  StarIcon,
  TruckIcon,
} from 'lucide-react';
import { useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localDayStart, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { isBackendOn, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as LoadNotice } from '@erp/components/CommerceBlocks';
import { ErpColumns, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { FlowStages } from '../components/FlowStages';
import { HubKpis, type PurchaseMetrics } from '../components/HubKpis';
import { LatestDeliveries, QuotesToAward, TopSuppliers } from '../components/HubPanels';
import { OpenOrders } from '../components/OpenOrders';
import { PanelLink } from '../components/parts';
import { budgetWarnings } from '../lib/budgetWarnings';
import { errorText } from '../lib/format';
import {
  AWAITING_GOODS,
  groupQuotes,
  isLate,
  OPEN_STATUSES,
  spendBySupplier,
  stepForMove,
  stepPermission,
} from '../lib/procurement';
import { refreshPurchasing } from '../lib/refresh';

const ORDER_FIELDS = [
  'id',
  'order_number',
  'supplier_id',
  'status',
  'issued_at',
  'expected_at',
  'total',
  'currency',
  'exchange_rate',
];
const BOARD_SAMPLE = 200;

function countWhere(entity: string, filter: Record<string, unknown>) {
  return (signal: AbortSignal) =>
    listEntities(entity, { size: 1, filter, fields: ['id'], signal }).then((p) => p.total);
}

/** Distinct, sorted ids for a stable resource key. */
function idsOf(rows: readonly ErpRecord[], field: string): string[] {
  return [...new Set(rows.map((row) => str(row[field])).filter(Boolean))].sort();
}

/**
 * `/erp/purchasing`: the procurement flow on one screen (linear-erp
 * `ProcurementSourcingHub`): requests for quotation, quotes to award, the
 * open purchase orders as a board you move through approval, and goods to
 * receive.
 */
/** Orders one `getPurchaseOrderApproveOutcomes` call previews (the server's cap). */
const APPROVE_OUTCOME_BATCH = 100;

export default function ProcurementHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const toast = useToast();
  const moving = useRef(false);
  const [movingOrder, setMovingOrder] = useState<string | null>(null);
  const enabled = useErpBootstrap().data?.enabledModules;
  const today = localIsoDay();
  const monthStart = localDayStart(`${today.slice(0, 7)}-01`);
  const canReceive = can('purchaseorder:receive') && isBackendOn(enabled, 'receiving');
  const canEmail = can('purchaseorder:edit');
  const canSeeSuppliers = can('vendor:view');
  const canSeeRfq = can('rfq:view');
  const canSeeQuotes = can('vendorquotation:view');
  const canSeeReceipts = can('goodsreceipt:view') && isBackendOn(enabled, 'inventory');

  const metrics = useErpResource('purchasing:metrics', (signal) =>
    callErpFunction<PurchaseMetrics>('getPurchaseOrderMetrics', {}, signal),
  );
  const canSeeRequests = can('purchaserequest:view');
  const requestsWaiting = useErpResource(
    canSeeRequests ? 'entity:PurchaseRequest:count:waiting' : null,
    countWhere('PurchaseRequest', { status: 'submitted' }),
  );
  const rfqOpen = useErpResource(
    canSeeRfq ? 'entity:RFQ:count:open' : null,
    countWhere('RFQ', { status: { $in: ['draft', 'sent'] } }),
  );
  const quotesOpen = useErpResource(
    canSeeQuotes ? 'entity:VendorQuotation:count:received' : null,
    countWhere('VendorQuotation', { status: 'received' }),
  );
  const receivedThisMonth = useErpResource(
    canSeeReceipts ? `entity:GoodsReceipt:count:${monthStart}` : null,
    countWhere('GoodsReceipt', { status: 'received', created_at: { $gte: monthStart } }),
  );
  const stageCounts = useErpResource('entity:PurchaseOrder:stage-counts', async (signal) => {
    const counts = await Promise.all(
      OPEN_STATUSES.map((status) => countWhere('PurchaseOrder', { status })(signal)),
    );
    return Object.fromEntries(OPEN_STATUSES.map((status, i) => [status, counts[i] ?? 0]));
  });
  const orders = useErpResource('entity:PurchaseOrder:board', (signal) =>
    listEntities('PurchaseOrder', {
      size: BOARD_SAMPLE,
      sort: '-issued_at',
      filter: { status: { $in: OPEN_STATUSES } },
      fields: ORDER_FIELDS,
      signal,
    }),
  );
  const recentOrders = useErpResource(
    canSeeSuppliers ? 'entity:PurchaseOrder:recent' : null,
    (signal) =>
      listEntities('PurchaseOrder', {
        size: BOARD_SAMPLE,
        sort: '-issued_at',
        fields: ORDER_FIELDS,
        signal,
      }),
  );
  const quotes = useErpResource(canSeeQuotes ? 'entity:VendorQuotation:to-award' : null, (signal) =>
    listEntities('VendorQuotation', {
      size: 50,
      sort: '-created_at',
      filter: { status: 'received' },
      fields: [
        'id',
        'quote_number',
        'rfq_id',
        'supplier_id',
        'supplier_name',
        'total_amount',
        'currency',
        'lead_time_days',
        'valid_until',
      ],
      signal,
    }),
  );
  const receipts = useErpResource(canSeeReceipts ? 'entity:GoodsReceipt:hub' : null, (signal) =>
    listEntities('GoodsReceipt', {
      size: 6,
      sort: '-received_at',
      fields: [
        'id',
        'receipt_number',
        'supplier_name',
        'warehouse_name',
        'received_at',
        'invoice_amount',
        'currency',
      ],
      signal,
    }),
  );

  const openOrders = useMemo(() => orders.data?.items ?? [], [orders.data?.items]);
  const ordersError = orders.error ?? orders.lastError ?? null;
  const boardStale = !orders.data || orders.loading || Boolean(ordersError);
  const approvableIds = useMemo(
    () =>
      openOrders
        .filter((o) => {
          const st = str(o['status']);
          return st === 'draft' || st === 'submitted';
        })
        .map((o) => String(o.id))
        .sort(),
    [openOrders],
  );
  const approveOutcomes = useErpResource(
    can('purchaseorder:approve') && approvableIds.length
      ? `purchasing:approve-outcomes:${approvableIds.join(',')}`
      : null,
    async (signal) => {
      // The server previews at most 100 orders a call.
      const outcomes: Record<string, string> = {};
      for (let start = 0; start < approvableIds.length; start += APPROVE_OUTCOME_BATCH) {
        const res = await callErpFunction<{ outcomes?: Record<string, string> }>(
          'getPurchaseOrderApproveOutcomes',
          { purchase_order_ids: approvableIds.slice(start, start + APPROVE_OUTCOME_BATCH) },
          signal,
        );
        Object.assign(outcomes, res.outcomes ?? {});
      }
      return { outcomes };
    },
  );
  const sampleOrders = useMemo(() => recentOrders.data?.items ?? [], [recentOrders.data]);
  const supplierIds = useMemo(
    () => idsOf([...openOrders, ...sampleOrders], 'supplier_id'),
    [openOrders, sampleOrders],
  );
  const suppliers = useErpResource(
    canSeeSuppliers && supplierIds.length ? `entity:Vendor:labels:${supplierIds.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Vendor', supplierIds, signal, labelFields('Vendor'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );
  const quoteGroups = useMemo(
    () => groupQuotes(quotes.data?.items ?? [], today),
    [quotes.data, today],
  );
  const rfqIds = useMemo(() => quoteGroups.map((g) => g.rfqId).sort(), [quoteGroups]);
  const rfqs = useErpResource(
    canSeeRfq && rfqIds.length ? `entity:RFQ:labels:${rfqIds.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('RFQ', rfqIds, signal);
      return new Map(rows.map((r) => [String(r.id), r]));
    },
  );
  const top = useMemo(
    () => spendBySupplier(sampleOrders, 5, currency ? { currency, company: currency } : undefined),
    [sampleOrders, currency],
  );
  const previewError = approveOutcomes.error ?? approveOutcomes.lastError ?? null;
  const approvalsReady = !approveOutcomes.loading && !previewError;
  const orderContext = useMemo(
    () => ({
      today,
      currency,
      canReceive: canReceive && !boardStale,
      canEmail: canEmail && !boardStale && !movingOrder,
      canSeeSuppliers,
      supplierName: (supplierId: string) =>
        canSeeSuppliers ? suppliers.data?.get(supplierId) : undefined,
      approveOutcome: (orderId: string) =>
        approvalsReady ? approveOutcomes.data?.outcomes?.[orderId] : undefined,
    }),
    [
      today,
      currency,
      canReceive,
      canEmail,
      canSeeSuppliers,
      suppliers.data,
      approveOutcomes.data,
      boardStale,
      approvalsReady,
      movingOrder,
    ],
  );

  // Exact counts per stage from the server; the board's sample may be cut short.
  const stageCount = (status: string) =>
    stageCounts.data?.[status] ?? openOrders.filter((o) => str(o['status']) === status).length;
  const toReceive = stageCount('sent') + stageCount('partially_received');
  // Late orders over all open orders, not only the board's sample.
  const lateCount = useErpResource(
    `entity:PurchaseOrder:late:${today}`,
    countWhere('PurchaseOrder', {
      status: { $in: [...AWAITING_GOODS] },
      expected_at: { $lt: `${today}T00:00:00Z` },
    }),
  );
  const sampleLate = useMemo(
    () => openOrders.filter((o) => isLate(o, today)).length,
    [openOrders, today],
  );
  const late = lateCount.data ?? sampleLate;
  const partial = Boolean(
    orders.data && (orders.data.hasMore || orders.data.total > openOrders.length),
  );
  const sampleCounts = partial && (!stageCounts.data || lateCount.data === undefined);

  const canMove = (order: ErpRecord, to: string) => {
    const step = stepForMove(str(order['status']), to);
    if (!step || boardStale || movingOrder || !can(stepPermission(step))) return false;
    if (step !== 'approve') return true;
    const outcome = orderContext.approveOutcome(String(order.id));
    return outcome === 'approve' || outcome === 'submit';
  };
  const move = async (order: ErpRecord, to: string) => {
    const step = stepForMove(str(order['status']), to);
    if (!step || moving.current || !canMove(order, to)) return;
    moving.current = true;
    setMovingOrder(String(order.id));
    try {
      const result = await callErpFunction<{ message?: string }>('approvePurchaseOrder', {
        purchase_order_id: order.id,
        action: step,
      });
      toast.push(result?.message ?? 'Purchase order updated', 'success');
      for (const warning of budgetWarnings(result)) toast.push(warning, 'warn');
      refreshPurchasing();
    } catch (err) {
      toast.push(errorText(err, 'The order did not move.'), 'error');
    } finally {
      orders.reload();
      approveOutcomes.reload();
      moving.current = false;
      setMovingOrder(null);
    }
  };

  const canCreateOrder = can('purchaseorder:create');
  const newOrderPath = erpModulePath('purchasing', 'new-order');
  const canReorder = canCreateOrder && isBackendOn(enabled, 'inventory');
  const reorderPath = erpModulePath('purchasing', 'reorder');

  const reloadAll = () => {
    refreshPurchasing();
    orders.reload();
    approveOutcomes.reload();
    metrics.reload();
    receipts.reload();
    receivedThisMonth.reload();
  };

  const quotesPanel = canSeeQuotes && (
    <QuotesToAward
      groups={quoteGroups}
      rfqs={canSeeRfq ? rfqs.data : undefined}
      loaded={Boolean(quotes.data)}
      error={quotes.error ?? quotes.lastError ?? null}
      onRetry={quotes.reload}
      currency={currency}
      canAward={!quotes.loading && can('rfq:edit') && can('purchaseorder:create')}
      canSeeRfqs={canSeeRfq}
    />
  );
  const topPanel = canSeeSuppliers && (
    <TopSuppliers
      top={top}
      supplierName={(supplierId) => suppliers.data?.get(supplierId)}
      loaded={Boolean(recentOrders.data)}
      error={recentOrders.error ?? recentOrders.lastError ?? null}
      onRetry={recentOrders.reload}
      sampleNote={
        (recentOrders.data?.total ?? 0) > sampleOrders.length
          ? `From the latest ${countOf(sampleOrders.length, 'order')}.`
          : undefined
      }
      currency={currency}
    />
  );
  const deliveriesPanel = canSeeReceipts && (
    <LatestDeliveries
      receipts={receipts.data?.items}
      error={receipts.error ?? receipts.lastError ?? null}
      onRetry={receipts.reload}
      currency={currency}
      canReceive={canReceive}
    />
  );

  return (
    <ErpPage
      size="large"
      icon={ClipboardListIcon}
      eyebrow="Purchasing"
      title="Purchasing"
      description="From request for quotation to goods on the shelf: what needs approving, sending, awarding and receiving."
      actions={
        <>
          {canCreateOrder && (
            <ButtonLink
              variant="primary"
              to={newOrderPath}
              icon={<PlusIcon className="size-3.5" />}
            >
              New purchase order
            </ButtonLink>
          )}
          {canReorder && (
            <ButtonLink
              variant="quiet"
              to={reorderPath}
              icon={<RefreshCcwIcon className="size-3.5" />}
            >
              Reorder suggestions
            </ButtonLink>
          )}
          <RefreshButton
            loading={orders.loading || metrics.loading}
            onClick={reloadAll}
            updatedAt={[orders.updatedAt, metrics.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Purchasing quick actions"
          actions={
            [
              ...(canCreateOrder
                ? [
                    {
                      id: 'new-po',
                      label: 'New purchase order',
                      icon: PlusIcon,
                      to: newOrderPath,
                      primary: true,
                    },
                  ]
                : []),
              ...(canReorder
                ? [
                    {
                      id: 'reorder',
                      label: 'Reorder suggestions',
                      icon: RefreshCcwIcon,
                      to: reorderPath,
                    },
                  ]
                : []),
              ...(canSeeRfq && can('rfq:create')
                ? [
                    {
                      id: 'new-rfq',
                      label: 'New RFQ',
                      icon: FilePlus2Icon,
                      to: erpModulePath('purchasing', 'new-rfq'),
                    },
                  ]
                : []),
              ...(canSeeSuppliers
                ? [
                    {
                      id: 'scorecards',
                      label: 'Scorecards',
                      icon: StarIcon,
                      to: erpModulePath('purchasing', 'scorecards'),
                    },
                  ]
                : []),
              ...(canSeeSuppliers
                ? [
                    {
                      id: 'suppliers',
                      label: 'Suppliers',
                      icon: TruckIcon,
                      to: erpModulePath('purchasing', 'suppliers'),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        <HubKpis
          metrics={metrics.data}
          error={metrics.error ?? metrics.lastError ?? null}
          loading={metrics.loading}
          onRetry={metrics.reload}
          currency={currency}
          waiting={stageCount('submitted')}
          drafts={stageCount('draft')}
          toReceive={toReceive}
          late={late}
        />

        <FlowStages
          counts={{
            requests: canSeeRequests ? requestsWaiting.data : null,
            rfqs: canSeeRfq ? rfqOpen.data : null,
            quotes: canSeeQuotes ? quotesOpen.data : null,
            inProgress: orders.data
              ? stageCount('draft') + stageCount('submitted') + stageCount('approved')
              : undefined,
            incoming: orders.data ? toReceive : undefined,
            received: canSeeReceipts ? receivedThisMonth.data : null,
          }}
        />
        {sampleCounts && (
          <p role="status" className="text-ink2">
            Some stage or late counts use only the latest {countOf(openOrders.length, 'open order')}
            .
          </p>
        )}

        {previewError && (
          <LoadNotice
            quiet
            what="purchase order approval outcomes"
            error={previewError}
            onRetry={approveOutcomes.reload}
          />
        )}
        <OpenOrders
          orders={openOrders}
          total={orders.data?.total ?? 0}
          partial={partial}
          refreshing={orders.loading}
          loaded={Boolean(orders.data)}
          error={ordersError}
          onRetry={orders.reload}
          context={orderContext}
          canMove={canMove}
          onMove={move}
          emptyAction={
            canCreateOrder ? (
              <PanelLink to={newOrderPath}>Create a purchase order</PanelLink>
            ) : canSeeRfq ? (
              <PanelLink to={erpModulePath('purchasing', 'rfqs')}>Requests for quotation</PanelLink>
            ) : undefined
          }
        />

        {quotesPanel && topPanel && deliveriesPanel ? (
          <ErpColumns template="minmax(0, 1.35fr) minmax(0, 1fr) minmax(0, 1fr)">
            {quotesPanel}
            {topPanel}
            {deliveriesPanel}
          </ErpColumns>
        ) : topPanel && quotesPanel ? (
          <ErpColumns template="minmax(0, 1.5fr) minmax(0, 1fr)">
            {quotesPanel}
            {topPanel}
          </ErpColumns>
        ) : (topPanel || quotesPanel) && deliveriesPanel ? (
          <ErpColumns template="minmax(0, 1.5fr) minmax(0, 1fr)">
            {topPanel || quotesPanel}
            {deliveriesPanel}
          </ErpColumns>
        ) : (
          topPanel || quotesPanel || deliveriesPanel
        )}
      </ErpStack>
    </ErpPage>
  );
}
