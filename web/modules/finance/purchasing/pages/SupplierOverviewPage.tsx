import { useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { HandCoinsIcon, PencilIcon, TruckIcon } from 'lucide-react';
import { Btn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { hasRefundableCredit } from '@erp/kit/refundCredit';
import { isBackendOn, num, str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { RecordActions, RecordPanels } from '@erp/components/RecordExtensions';
import { RecordTemplateButton } from '@erp/components/RecordTemplateButton';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpStack, SplitView } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { RefundCreditSheet, useRefundableCredit } from '@erp/components/RefundCreditSheet';
import { SupplierPriceList } from '@erp/components/SupplierPriceList';
import { BackLink, PanelLink } from '../components/parts';
import { SupplierKpis } from '../components/SupplierKpis';
import { SupplierOrders } from '../components/SupplierOrders';
import {
  OpenBills,
  SupplierContracts,
  SupplierNotes,
  type OpenItem,
} from '../components/SupplierInspector';
import { SupplierBankDetails, SupplierTaxDetails } from '../components/SupplierDetails';
import { MonthlySpend, SupplierBand, SupplierDeliveries } from '../components/SupplierPanels';
import { contractState, spendByMonth } from '../lib/procurement';

const ORDER_SAMPLE = 200;

/**
 * `/erp/purchasing/suppliers/:id`: one supplier in the round (linear-erp
 * `SupplierOverviewContent`): what you ordered and received from them, and
 * beside it, in a panel the viewer can hide, what you owe them (finance
 * `getOpenItems`, with "Refund credit" while they owe you back), their
 * contracts and notes.
 */
export default function SupplierOverviewPage() {
  const { id = '' } = useParams<{ id: string }>();
  const can = useErpCan();
  const companyCurrency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const today = localIsoDay();
  const canSeeContracts = can('vendorcontracts:view');
  const canSeeBank = can('vendorbank:view');
  const canSeeOrders = can('purchaseorder:view') && isBackendOn(enabled, 'purchasing');
  const canReceive = can('purchaseorder:receive') && isBackendOn(enabled, 'receiving');

  const vendor = useErpResource(id ? `entity:Vendor:detail:${id}` : null, async (signal) => {
    const page = await listEntities('Vendor', {
      size: 1,
      filter: { id },
      fields: [
        'id',
        'name',
        'vendor_code',
        'contact_name',
        'email',
        'phone',
        'payment_terms',
        'currency',
        'current_balance',
        'status',
        'description',
        'created_at',
        'tax_id',
        'tax_treatment',
        'registration_number',
        'address',
        'city',
        'country',
        'custom_fields',
        ...(canSeeBank ? ['bank_name', 'bank_account_number', 'iban', 'swift'] : []),
      ],
      signal,
    });
    return page.items[0] ?? null;
  });
  const orders = useErpResource(
    id && canSeeOrders ? `entity:PurchaseOrder:supplier:${id}` : null,
    (signal) =>
      listEntities('PurchaseOrder', {
        size: ORDER_SAMPLE,
        sort: '-issued_at',
        filter: { supplier_id: id },
        fields: [
          'id',
          'order_number',
          'status',
          'issued_at',
          'expected_at',
          'received_at',
          'total',
          'currency',
          'exchange_rate',
          'created_at',
        ],
        signal,
      }),
  );
  const orderIds = useMemo(
    () => (orders.data?.items ?? []).slice(0, 100).map((o) => String(o.id)),
    [orders.data],
  );
  const canSeeReceipts =
    canSeeOrders && can('goodsreceipt:view') && isBackendOn(enabled, 'inventory');
  const receipts = useErpResource(
    canSeeReceipts && orderIds.length
      ? `entity:GoodsReceipt:supplier:${id}:${orderIds.join(',')}`
      : null,
    (signal) =>
      listEntities('GoodsReceipt', {
        size: 25,
        sort: '-received_at',
        filter: { purchase_order_id: { $in: orderIds } },
        fields: [
          'id',
          'receipt_number',
          'po_number',
          'warehouse_name',
          'received_at',
          'invoice_amount',
          'currency',
          'discrepancy_noted',
        ],
        signal,
      }),
  );
  const contracts = useErpResource(
    id && canSeeContracts ? `entity:VendorContract:supplier:${id}` : null,
    (signal) =>
      listEntities('VendorContract', {
        size: 20,
        sort: '-created_at',
        filter: { vendor_id: id },
        fields: [
          'id',
          'contract_number',
          'name',
          'status',
          'start_date',
          'end_date',
          'minimum_order_amount',
          'currency',
        ],
        signal,
      }),
  );
  const canSeeBills = can('invoice:view') && isBackendOn(enabled, 'finance');
  const openItems = useErpResource(
    id && canSeeBills ? `finance:open-items:payable:${id}` : null,
    (signal) =>
      callErpFunction<{ items?: OpenItem[]; total?: number }>(
        'getOpenItems',
        { side: 'payable', party_id: id },
        signal,
      ),
  );
  const canRefund = canSeeBills && can('payment:create');
  const refundable = useRefundableCredit('payable', id, canRefund);
  const creditError = refundable.lastError ?? refundable.error;
  const credit = canRefund && !creditError ? refundable.data : undefined;
  const [refunding, setRefunding] = useState(false);

  const orderRows = useMemo(() => orders.data?.items ?? [], [orders.data]);
  // The chart is in the supplier's currency, the one its orders are in.
  const spendCurrency = str(vendor.data?.['currency']) || companyCurrency;
  const months = useMemo(
    () =>
      spendByMonth(
        orderRows,
        today,
        6,
        spendCurrency ? { currency: spendCurrency, company: companyCurrency ?? '' } : undefined,
      ),
    [orderRows, today, spendCurrency, companyCurrency],
  );
  const contractRows = contracts.data?.items;
  const contractStates = useMemo(
    () => (contractRows ?? []).map((c) => contractState(c, today)),
    [contractRows, today],
  );

  if (vendor.error && !vendor.data) {
    return (
      <ErpPage size="large" icon={TruckIcon} eyebrow="Purchasing" title="Supplier">
        <LoadFailed
          title="Could not load this supplier."
          error={vendor.error}
          onRetry={vendor.reload}
        />
      </ErpPage>
    );
  }
  if (vendor.data === null) {
    return (
      <ErpPage size="large" icon={TruckIcon} eyebrow="Purchasing" title="Supplier not found">
        <EmptyState
          icon={<TruckIcon />}
          title="This supplier was not found"
          hint="It may have been deleted, or belong to another company."
          action={
            <PanelLink to={erpModulePath('purchasing', 'suppliers')}>Back to suppliers</PanelLink>
          }
        />
      </ErpPage>
    );
  }
  const v = vendor.data;
  if (!v) {
    return (
      <ErpPage size="large" icon={TruckIcon} eyebrow="Purchasing" title="Supplier">
        <ErpStack role="status" aria-label="Loading the supplier">
          <Skeleton className="h-24" />
          <KpiStripSkeleton count={6} />
          <Skeleton className="h-64" />
        </ErpStack>
      </ErpPage>
    );
  }

  const name = str(v['name']) || 'Supplier';
  const currency = str(v['currency']) || companyCurrency;
  const ordersError = orders.data ? null : orders.error;
  const notes = str(v['description']);

  const main = (
    <ErpStack>
      {canSeeOrders && (
        <SupplierOrders
          key={id}
          supplierId={id}
          name={name}
          orders={orderRows}
          total={orders.data?.total ?? orderRows.length}
          canReceive={canReceive}
          loading={orders.loading && !orders.data}
          error={orders.error}
          onRetry={orders.reload}
          today={today}
          currency={currency}
        />
      )}
      <SupplierPriceList side="supplier" id={id} />
      <CustomFieldsSection entity="Vendor" record={v} permission="vendor:edit" />
      <RecordPanels entity="Vendor" record={v} tabs />
      {canSeeOrders && (
        <ErpGrid min="20rem" fit align="start">
          <MonthlySpend
            months={months}
            currency={currency}
            loaded={Boolean(orders.data)}
            error={ordersError}
          />
          {canSeeReceipts && (
            <SupplierDeliveries
              receipts={receipts.data?.items}
              error={receipts.error ?? ordersError}
              quiet={!receipts.error}
              onRetry={receipts.reload}
              ordersLoaded={Boolean(orders.data)}
              hasOrders={orderIds.length > 0}
            />
          )}
        </ErpGrid>
      )}
    </ErpStack>
  );

  return (
    <ErpPage
      size="large"
      icon={TruckIcon}
      eyebrow="Purchasing · Supplier"
      title={name}
      description={str(v['vendor_code']) ? `Code ${str(v['vendor_code'])}` : undefined}
      actions={
        <>
          {can('vendor:edit') && (
            <ButtonLink
              variant="quiet"
              to={`${erpModulePath('purchasing', 'suppliers')}?record=${encodeURIComponent(id)}`}
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit
            </ButtonLink>
          )}
          <RecordActions entity="Vendor" record={v} />
          <RecordTemplateButton entity="Vendor" record={v} />
          <RefreshButton
            loading={vendor.loading || orders.loading}
            updatedAt={[vendor.updatedAt, orders.updatedAt]}
            onClick={() => {
              vendor.reload();
              if (canSeeOrders) orders.reload();
              if (canSeeReceipts) receipts.reload();
              contracts.reload();
              openItems.reload();
              refundable.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        <BackLink to={erpModulePath('purchasing', 'suppliers')}>Suppliers</BackLink>
        <RecordAutomationBar entity="Vendor" recordId={id} recordLabel={name} record={v} />
        <SupplierBand vendor={v} name={name} currency={currency} />

        <SupplierKpis
          supplierId={id}
          orders={orderRows}
          ordersTotal={orders.data?.total ?? 0}
          ordersState={
            !canSeeOrders
              ? 'restricted'
              : orders.data
                ? 'ready'
                : orders.error
                  ? 'failed'
                  : 'loading'
          }
          busy={orders.loading || openItems.loading}
          today={today}
          currency={currency}
          companyCurrency={companyCurrency}
          balance={num(v['current_balance'])}
          openItems={openItems.data}
          contractStates={canSeeContracts && contractRows ? contractStates : undefined}
        />

        <SplitView
          inspectorTitle="Account and terms"
          inspector={
            <>
              {canSeeBills && (
                <OpenBills
                  items={openItems.data ? (openItems.data.items ?? []) : undefined}
                  error={openItems.error}
                  onRetry={openItems.reload}
                  today={today}
                  currency={companyCurrency}
                  action={
                    hasRefundableCredit(credit) ? (
                      <Btn
                        size="sm"
                        variant="ghost"
                        icon={<HandCoinsIcon className="size-3.5" />}
                        onClick={() => setRefunding(true)}
                      >
                        Refund credit
                      </Btn>
                    ) : undefined
                  }
                />
              )}
              {canRefund && creditError && (
                <LoadFailed
                  bare
                  title="Could not load refundable credit."
                  error={creditError}
                  onRetry={refundable.reload}
                />
              )}
              {canSeeContracts && (
                <SupplierContracts
                  contracts={contractRows}
                  states={contractStates}
                  error={contracts.error}
                  onRetry={contracts.reload}
                  currency={currency}
                  canCreate={can('vendorcontracts:create')}
                />
              )}
              <SupplierTaxDetails vendor={v} />
              {canSeeBank && <SupplierBankDetails vendor={v} />}
              {notes && <SupplierNotes text={notes} />}
            </>
          }
        >
          {main}
        </SplitView>
      </ErpStack>
      {refunding && credit && (
        <RefundCreditSheet
          side="payable"
          partyId={id}
          credit={credit}
          onClose={() => setRefunding(false)}
          onRefunded={() => {
            vendor.reload();
            openItems.reload();
            refundable.reload();
          }}
        />
      )}
    </ErpPage>
  );
}
