import { useCallback, useRef, useState } from 'react';
import { ClipboardListIcon, ListChecksIcon, PackageCheckIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DownloadPdfButton } from '@erp/components/DownloadPdfButton';
import { ErpFormError } from '@erp/components/ErpFormError';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { RecordActions, RecordPanels } from '@erp/components/RecordExtensions';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { matchTerms } from '@erp/kit/termSearch';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { collectPages } from '@erp/kit/collectPages';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import {
  deleteEntity,
  fetchEntitiesById,
  getEntity,
  listEntities,
  updateEntity,
} from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { AddOrderLine } from '../components/AddOrderLine';
import { OrderBills, orderCanBeBilled } from '../components/OrderBills';
import { OrderLineRow, remainingUnits } from '../components/OrderLineRow';
import { OrderWarehouse } from '../components/OrderWarehouse';
import { BackLink, PanelFailed, PanelLink, PanelSkeleton, Term } from '../components/parts';
import { budgetWarnings } from '../lib/budgetWarnings';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { orderDeliveryAddress } from '../lib/deliveryAddress';
import { errorText, mediumDay } from '../lib/format';
import { chipTone, optionOf, PAYMENT_TERMS } from '../lib/options';
import { AWAITING_GOODS, orderStatus } from '../lib/procurement';
import { refreshPurchasing } from '../lib/refresh';

const LINE_FIELDS = [
  ...['id', 'product_id', 'product_variant_id', 'description', 'quantity', 'received_quantity'],
  ...['unit_price', 'discount_amount', 'line_total', 'created_at'],
  ...['unit_of_measure', 'units_per_pack', 'pack_quantity', 'pack_price'],
];
/** The server takes line changes only while an order is a draft or was rejected. */
const REWORKABLE = new Set(['draft', 'rejected']);
const FIGURES = ['Quantity', 'Received', 'Remaining', 'Unit price', 'Discount', 'Line total'];
const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');
const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';
const ORDERS = erpModulePath('purchasing', 'orders');

function fixedReason(status: string): string {
  if (status === 'submitted')
    return 'Lines are fixed once an order is submitted; have it rejected to rework it.';
  if (status === 'cancelled') return 'This order was cancelled; its lines stay as they were.';
  return 'Lines are fixed once an order is approved.';
}

function Missing({ title, hint }: { readonly title: string; readonly hint: string }) {
  return (
    <EmptyState
      icon={<ClipboardListIcon />}
      title={title}
      hint={hint}
      action={<PanelLink to={ORDERS}>Purchase orders</PanelLink>}
    />
  );
}

/** `/erp/purchasing/order?id=…`: one purchase order with its lines, editable while it is reworked. */
export default function PurchaseOrderPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (id) return <OrderScreen key={id} id={id} />;
  return (
    <ErpPage size="default" icon={ClipboardListIcon} eyebrow="Purchasing" title="Purchase order">
      <Missing title="No purchase order chosen" hint="Open one from the purchase orders list." />
    </ErpPage>
  );
}

function OrderScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const toast = useToast();
  const companyCurrency = useErpCurrency();
  const writingRef = useRef(false);
  const [pending, setPending] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [outstandingOnly, setOutstandingOnly] = useState(false);
  const [added, setAdded] = useState(0);
  const [confirmRemove, setConfirmRemove] = useState<{
    readonly id: string;
    readonly label: string;
  } | null>(null);
  const [dirtyLineIds, setDirtyLineIds] = useState<ReadonlySet<string>>(() => new Set());
  const setLineDirty = useCallback((lineId: string, dirty: boolean) => {
    setDirtyLineIds((prev) => {
      if (prev.has(lineId) === dirty) return prev;
      const next = new Set(prev);
      if (dirty) next.add(lineId);
      else next.delete(lineId);
      return next;
    });
  }, []);
  const { prompt: unsavedPrompt } = useUnsavedChanges(dirtyLineIds.size > 0, {
    body: 'Your changes to the order lines have not been saved.',
  });

  // Both keys start with `entity:PurchaseOrder`, so `refreshPurchasing` re-reads them.
  const order = useErpResource(`entity:PurchaseOrder:record:${id}`, (signal) =>
    getEntity('PurchaseOrder', id, signal),
  );
  const lines = useErpResource(`entity:PurchaseOrderItem:record:${id}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('PurchaseOrderItem', {
          page,
          size,
          sort: 'created_at',
          filter: { purchase_order_id: id },
          fields: LINE_FIELDS,
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const po = order.data;
  const supplierId = str(po?.['supplier_id']);
  const supplier = useErpResource(
    supplierId ? `entity:Vendor:po-record:${supplierId}` : null,
    async (signal) => {
      const [row] = await fetchEntitiesById('Vendor', [supplierId], signal, labelFields('Vendor'));
      return row ? pickRecordLabel(row) : '';
    },
  );
  const rows = lines.data?.items ?? [];
  const productIds = [...new Set(rows.map((l) => str(l['product_id'])).filter(Boolean))].sort();
  const variantIds = [
    ...new Set(rows.map((l) => str(l['product_variant_id'])).filter(Boolean)),
  ].sort();
  const names = useErpResource(
    productIds.length
      ? `entity:Product:po-record:${productIds.join(',')}|${variantIds.join(',')}`
      : null,
    async (signal) => {
      const [products, variants] = await Promise.all([
        fetchEntitiesById('Product', productIds, signal, labelFields('Product')),
        variantIds.length
          ? fetchEntitiesById('ProductVariant', variantIds, signal, labelFields('ProductVariant'))
          : [],
      ]);
      return new Map(
        [...products, ...variants].map((row) => [String(row.id), pickRecordLabel(row)]),
      );
    },
  );

  if (!po) {
    return (
      <ErpPage size="default" icon={ClipboardListIcon} eyebrow="Purchasing" title="Purchase order">
        {order.errorStatus === 404 ? (
          <Missing
            title="This purchase order was not found"
            hint="It may have been deleted, or belong to another company."
          />
        ) : order.error ? (
          <LoadFailed
            title="Could not load this purchase order."
            error={order.error}
            onRetry={order.reload}
          />
        ) : (
          <Skeleton ariaLabel="Loading the purchase order" className="h-64" />
        )}
      </ErpPage>
    );
  }

  const status = str(po['status']) || 'draft';
  const shownStatus = orderStatus(status);
  const reworkable = REWORKABLE.has(status);
  const editable = reworkable && can('purchaseorder:edit');
  const receivable =
    AWAITING_GOODS.has(status) &&
    can('purchaseorder:receive') &&
    (!enabled || enabled.size === 0 || enabled.has('receiving'));
  const busy = pending !== null || order.loading || lines.loading;
  const currency = str(po['currency']) || companyCurrency;
  const money = (value: unknown) => formatMoney(num(value), currency);
  const matches = matchTerms(query);
  const visibleLines = new Set(
    rows.filter(
      (line) =>
        (!outstandingOnly || remainingUnits(line) > 0) &&
        matches(
          str(line.description),
          str(line.product_id),
          str(line.product_variant_id),
          names.data?.get(str(line.product_id)) ?? '',
          names.data?.get(str(line.product_variant_id)) ?? '',
        ),
    ),
  );
  const terms = str(po['payment_terms']);
  const notes = str(po['notes']);
  const rejection = status === 'rejected' ? str(po['rejection_reason']) : '';
  const overBudget = budgetWarnings(po).join('; ');

  /** Runs one line change; the server re-derives the totals, so the order is read again. */
  async function write(key: string, run: () => Promise<unknown>, done: string) {
    if (writingRef.current) return;
    writingRef.current = true;
    setPending(key);
    setError(null);
    try {
      await run();
      refreshPurchasing();
      toast.push(done, 'success');
      if (key === 'add') setAdded((n) => n + 1);
      if (key.startsWith('remove:')) setConfirmRemove(null);
    } catch (cause) {
      setError(errorText(cause, 'The change to the order was not saved.'));
      order.reload();
      lines.reload();
    } finally {
      writingRef.current = false;
      setPending(null);
    }
  }
  const saveLine = (lineId: string, values: Record<string, unknown>) =>
    void write(
      `save:${lineId}`,
      () => updateEntity('PurchaseOrderItem', lineId, values),
      'Line saved',
    );
  const removeLine = (lineId: string) =>
    void write(`remove:${lineId}`, () => deleteEntity('PurchaseOrderItem', lineId), 'Line removed');
  const addLine = (lineId: string, values: Record<string, unknown>) => {
    const line = { ...values, purchase_order_id: id };
    void write('add', () => createRecordOnce('PurchaseOrderItem', lineId, line), 'Line added');
  };

  return (
    <ErpPage
      size="default"
      icon={ClipboardListIcon}
      eyebrow="Purchasing · Purchase order"
      title={str(po['order_number']) || 'Purchase order'}
      actions={
        <>
          {receivable && (
            <ButtonLink
              variant="primary"
              to={`${erpModulePath('inventory', 'receive')}?order=${encodeURIComponent(id)}`}
              icon={<PackageCheckIcon className="size-3.5" />}
            >
              Receive goods
            </ButtonLink>
          )}
          <RecordActions entity="PurchaseOrder" record={po} />
          <DownloadPdfButton document="purchase_order" id={id} />
          <ButtonLink
            variant="quiet"
            to={`${ORDERS}?record=${encodeURIComponent(id)}`}
            icon={<ListChecksIcon className="size-3.5" />}
          >
            Order actions
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
        <BackLink to={ORDERS}>Purchase orders</BackLink>
        <ArchivedRibbon record={po} />
        <div className="flex flex-wrap items-center gap-2">
          <RecordAutomationBar
            entity="PurchaseOrder"
            recordId={id}
            recordLabel={str(po['order_number'])}
            record={po}
          />
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'purchasing.po_policy',
              title: 'Purchase order policy',
              entityType: 'PurchaseOrder',
              entityId: id,
            }}
          >
            PO policy flow
          </LogicFlowButton>
        </div>
        <ErpSection title="Order" padded>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(12rem,1fr)]">
            <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1')}>
              <Term label="Supplier">
                {supplierId ? (
                  <PanelLink to={erpModulePath('purchasing', `suppliers/${supplierId}`)}>
                    {supplier.data || 'Supplier'}
                  </PanelLink>
                ) : (
                  '—'
                )}
              </Term>
              <Term label="Status">
                <Chip tone={chipTone(shownStatus.tone)} icon={null}>
                  {shownStatus.label}
                </Chip>
              </Term>
              {rejection && <Term label="Rejected because">{rejection}</Term>}
              {overBudget && (
                <Term label="Budget">
                  {can('budget:view') ? (
                    <PanelLink to={erpModulePath('budgeting')}>{overBudget}</PanelLink>
                  ) : (
                    overBudget
                  )}
                </Term>
              )}
              <Term label="Issued">{mediumDay(po['issued_at'])}</Term>
              <Term label="Expected">{mediumDay(po['expected_at'])}</Term>
              <Term label="Currency">{currency || '—'}</Term>
              <Term label="Payment terms">
                {optionOf(PAYMENT_TERMS, terms)?.label ?? (terms || '—')}
              </Term>
              <OrderWarehouse
                warehouse={str(po['warehouse_id'])}
                editable={editable}
                disabled={busy}
                onChange={(next) =>
                  void write(
                    'warehouse',
                    () => updateEntity('PurchaseOrder', id, { warehouse_id: next || null }),
                    'Warehouse saved',
                  )
                }
              />
              <Term label="Deliver to">{orderDeliveryAddress(po) || 'Your company address'}</Term>
              {notes && (
                <Term label="Notes">
                  <span className="whitespace-pre-line">{notes}</span>
                </Term>
              )}
            </dl>
            <dl
              aria-label="Totals"
              className={cn(chromeText.sm, 'm-0 grid h-fit grid-cols-[1fr_auto] gap-x-4 gap-y-1')}
            >
              <Term label="Discount">{money(po['discount_total'])}</Term>
              <Term label="Subtotal">{money(po['subtotal'])}</Term>
              <Term label="Tax">{money(po['tax_total'])}</Term>
              <Term label="Total">
                <strong>{money(po['total'])}</strong>
              </Term>
            </dl>
          </div>
        </ErpSection>
        <CustomFieldsSection entity="PurchaseOrder" record={po} permission="purchaseorder:edit" />
        <RecordPanels entity="PurchaseOrder" record={po} tabs />
        <ErpSection title="Lines" count={lines.data ? visibleLines.size : undefined}>
          {rows.length > 0 && (
            <div className="flex flex-wrap items-center gap-3 p-2">
              <SearchField
                label="Find order lines"
                value={query}
                onChange={setQuery}
                placeholder="Product, variant or description"
              />
              <ErpSwitch
                label="Still to receive"
                checked={outstandingOnly}
                onChange={setOutstandingOnly}
              />
            </div>
          )}
          {rows.length > 0 && !visibleLines.size && (
            <p role="status">No order lines match these filters.</p>
          )}
          {!editable && (
            <p className={cn(chromeText.sm, PAD, 'm-0 border-b border-edge text-ink3')}>
              {reworkable
                ? 'Your role can view this order but not change its lines.'
                : fixedReason(status)}
            </p>
          )}
          {lines.data ? (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse">
                <caption className="sr-only">Order lines</caption>
                <thead>
                  <tr className="border-b border-edge bg-panel2">
                    {['Product', 'Description', ...FIGURES].map((label) => (
                      <th
                        key={label}
                        scope="col"
                        className={cn(HEAD, FIGURES.includes(label) ? 'erp-num' : 'text-start')}
                      >
                        {label}
                      </th>
                    ))}
                    {editable && (
                      <th scope="col" className={CELL}>
                        <span className="sr-only">Changes</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((line) => (
                    <OrderLineRow
                      key={String(line.id)}
                      hidden={!visibleLines.has(line)}
                      line={line}
                      names={names.data}
                      currency={currency}
                      editable={editable}
                      busy={busy}
                      saving={pending === `save:${String(line.id)}`}
                      onSave={(values) => saveLine(String(line.id), values)}
                      onRemove={
                        rows.length > 1
                          ? (label) => setConfirmRemove({ id: String(line.id), label })
                          : undefined
                      }
                      onDirtyChange={setLineDirty}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          ) : lines.error ? (
            <PanelFailed what="the order's lines" error={lines.error} onRetry={lines.reload} />
          ) : (
            <PanelSkeleton className="h-24" />
          )}
          {error && (
            <div className={PAD}>
              <ErpFormError>{error}</ErpFormError>
            </div>
          )}
          {editable && lines.data && (
            <AddOrderLine
              key={added}
              supplier={supplierId}
              currency={currency}
              busy={busy}
              adding={pending === 'add'}
              onAdd={addLine}
            />
          )}
        </ErpSection>
        {orderCanBeBilled(status) && (
          <OrderBills
            orderId={id}
            currency={currency}
            canIssue={can('invoice:edit')}
            canReturn={can('purchaseorder:receive')}
          />
        )}
      </ErpStack>
      <ConfirmDialog
        open={confirmRemove !== null}
        title="Remove order line?"
        body={
          confirmRemove
            ? `Remove ${confirmRemove.label} from this purchase order? The totals will update once removed.`
            : ''
        }
        confirmLabel="Remove line"
        busyLabel="Removing…"
        busy={confirmRemove !== null && pending === `remove:${confirmRemove.id}`}
        onConfirm={() => {
          if (confirmRemove) removeLine(confirmRemove.id);
        }}
        onClose={() => {
          if (pending === null) setConfirmRemove(null);
        }}
      />
      {unsavedPrompt}
    </ErpPage>
  );
}
