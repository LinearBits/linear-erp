import { useMemo, type ReactNode } from 'react';
import { ClipboardListIcon, TruckIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { isBackendOn, num, str } from '@erp/kit/supplyStock';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { SupplierPriceList } from '@erp/components/SupplierPriceList';
import { purchasesBySupplier, type SupplierPurchases } from '../lib/product';
import { TextLink } from '../components/links';
import { dayOf, PanelError, PanelSkeleton } from './ProductDetailParts';

const LINE_FIELDS = [
  'id',
  'purchase_order_id',
  'quantity',
  'received_quantity',
  'unit_price',
  'line_total',
  'created_at',
];
const ORDER_FIELDS = [
  'id',
  'order_number',
  'supplier_id',
  'status',
  'issued_at',
  'currency',
  'created_at',
];

function Figure({
  label,
  children,
  strong = false,
}: {
  readonly label: string;
  readonly children: ReactNode;
  readonly strong?: boolean;
}) {
  return (
    <span className="flex flex-col sm:items-end">
      <span className={cn(chromeText.xs, 'text-ink3')}>{label}</span>
      <span className={cn(chromeText.sm, 'erp-num text-ink', strong && 'font-semibold')}>
        {children}
      </span>
    </span>
  );
}

function SupplierRow({
  purchase,
  name,
  currency,
  showCurrency,
}: {
  readonly purchase: SupplierPurchases;
  readonly name: ReactNode;
  readonly currency: string | undefined;
  /** The supplier was paid in more than one currency: say which this row is. */
  readonly showCurrency: boolean;
}) {
  const code = purchase.currency || currency;
  const change =
    purchase.averagePrice > 0
      ? (purchase.lastPrice - purchase.averagePrice) / purchase.averagePrice
      : 0;
  return (
    <li className="grid gap-2 px-3 py-2.5 sm:grid-cols-[minmax(0,1fr)_repeat(3,minmax(6rem,auto))] sm:items-center sm:gap-x-6">
      <span className="min-w-0">
        <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>{name}</span>
        <span className={cn(chromeText.xs, 'block text-ink3')}>
          {`${countOf(purchase.orders, 'order')}${showCurrency && code ? ` in ${code}` : ''} · last ${dayOf(purchase.lastOrdered)}`}
        </span>
      </span>
      <Figure label="Last price" strong>
        {formatMoney(purchase.lastPrice, code)}
        {Math.abs(change) >= 0.005 && (
          <span className={cn('ms-1 font-normal', change > 0 ? 'text-bad' : 'text-good')}>
            {`${change > 0 ? '▲' : '▼'}${formatPercent(Math.abs(change) * 100, 0)}`}
          </span>
        )}
      </Figure>
      <Figure label="Average">{formatMoney(purchase.averagePrice, code)}</Figure>
      <Figure label="Received">
        {`${formatQuantity(purchase.received)} / ${formatQuantity(purchase.quantity)}`}
      </Figure>
    </li>
  );
}

export function ProductSuppliersTab({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  const id = String(product.id);
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const canSeeOrders = can('purchaseorder:view') && isBackendOn(enabled, 'purchasing');
  const lines = useErpResource(
    canSeeOrders ? `entity:PurchaseOrder:product-lines:${id}` : null,
    (signal) =>
      listEntities('PurchaseOrderItem', {
        size: 200,
        sort: '-created_at',
        filter: { product_id: id },
        fields: LINE_FIELDS,
        signal,
      }),
  );
  const orderIds = useMemo(
    () =>
      [
        ...new Set(
          (lines.data?.items ?? []).map((l) => str(l['purchase_order_id'])).filter(Boolean),
        ),
      ].sort(),
    [lines.data],
  );
  const orders = useErpResource(
    orderIds.length ? `entity:PurchaseOrder:product-orders:${id}:${orderIds.join(',')}` : null,
    async (signal) => {
      const page = await listEntities('PurchaseOrder', {
        size: orderIds.length,
        filter: { id: { $in: orderIds } },
        fields: ORDER_FIELDS,
        signal,
      });
      return new Map(page.items.map((o) => [String(o.id), o]));
    },
  );
  const summary = useMemo(
    () =>
      orders.data ? purchasesBySupplier(lines.data?.items ?? [], orders.data, currency ?? '') : [],
    [lines.data, orders.data, currency],
  );
  const rowsPerSupplier = new Map<string, number>();
  for (const s of summary) {
    rowsPerSupplier.set(s.supplierId, (rowsPerSupplier.get(s.supplierId) ?? 0) + 1);
  }
  const defaultSupplier = str(product['supplier_id']);
  const supplierIds = [...new Set([defaultSupplier, ...summary.map((s) => s.supplierId)])]
    .filter(Boolean)
    .sort();
  const suppliers = useErpResource(
    supplierIds.length ? `entity:Vendor:labels:${supplierIds.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Vendor', supplierIds, signal, labelFields('Vendor'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );
  const supplierName = (sid: string): ReactNode => {
    const label = suppliers.data?.get(sid) ?? 'Supplier';
    return can('vendor:view') ? (
      <TextLink to={erpModulePath('purchasing', `suppliers/${sid}`)}>{label}</TextLink>
    ) : (
      label
    );
  };
  const cost = num(product['cost_price']);
  const leadDays = num(product['lead_time_days']);

  return (
    <ErpColumns cols={3}>
      <ErpPanel title="Usual supplier">
        {defaultSupplier ? (
          <div className="flex flex-col gap-1 px-3 py-3">
            <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
              {supplierName(defaultSupplier)}
            </p>
            <p className={cn(chromeText.xs, 'text-ink3')}>
              {[
                leadDays > 0 ? `${countOf(leadDays, 'day')} lead time` : '',
                cost > 0 ? `cost ${formatMoney(cost, currency)}` : '',
              ]
                .filter(Boolean)
                .join(' · ') || 'Set on the product form'}
            </p>
          </div>
        ) : (
          <EmptyState
            icon={<TruckIcon />}
            title="No usual supplier"
            hint="Set one on the product so reorders know who to ask."
          />
        )}
        {can('purchaseorder:create') && (
          <p className="border-t border-edge px-3 py-2">
            <TextLink to={erpModulePath('purchasing', 'reorder')}>Reorder suggestions</TextLink>
          </p>
        )}
      </ErpPanel>
      <ErpSection
        title="Bought from"
        landmark
        count={orders.data || (lines.data && orderIds.length === 0) ? summary.length : undefined}
        description="Purchase orders that include this product, by supplier, latest first"
        className="lg:col-span-2"
      >
        {!canSeeOrders ? (
          <EmptyState
            icon={<ClipboardListIcon />}
            title="Purchase orders are not visible to your role"
          />
        ) : lines.error || orders.error ? (
          <PanelError
            what="purchases"
            error={lines.error ?? orders.error ?? ''}
            onRetry={() => {
              lines.reload();
              orders.reload();
            }}
          />
        ) : !lines.data || (orderIds.length > 0 && !orders.data) ? (
          <PanelSkeleton className="h-32" />
        ) : summary.length === 0 ? (
          <EmptyState
            icon={<ClipboardListIcon />}
            title="Never ordered yet"
            hint="Purchase orders that include this product summarize here by supplier."
          />
        ) : (
          <ul className="divide-y divide-edge" aria-label="Suppliers this product was bought from">
            {summary.map((s) => (
              <SupplierRow
                key={`${s.supplierId}|${s.currency}`}
                purchase={s}
                name={supplierName(s.supplierId)}
                currency={currency}
                showCurrency={(rowsPerSupplier.get(s.supplierId) ?? 0) > 1}
              />
            ))}
          </ul>
        )}
      </ErpSection>
      <SupplierPriceList side="product" id={id} className="lg:col-span-3" />
    </ErpColumns>
  );
}
