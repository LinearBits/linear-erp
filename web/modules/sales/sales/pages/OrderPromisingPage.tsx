import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  CalendarClockIcon,
  CircleCheckIcon,
  PackageSearchIcon,
  PackageXIcon,
  ShoppingCartIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { PromiseCalculator } from '../components/PromiseCalculator';
import {
  fetchOrderPromising,
  formatPromiseQuantity as formatQuantity,
  orderName,
  orderPath,
  productCopy,
  riskCopy,
  shortProductsByOrder,
  supplyNotes,
  type OrderAtRisk,
  type PromiseDay,
  type PromisedProduct,
  type PromiseShortfall,
} from '../lib/orderPromising';

const orderKey = (order: OrderAtRisk) => order.order_id;
const productKey = (product: PromisedProduct) => product.product_id;
const dayKey = (row: PromiseDay) => row.day;
const shortfallKey = (line: PromiseShortfall) => line.order_id;
const productName = (product: PromisedProduct) => product.name || 'Unnamed product';
const dueText = (due: string) => (due ? dayLongLabel(due) : 'No delivery day');

const ORDER_COLUMNS: readonly DataTableColumn<OrderAtRisk>[] = [
  {
    key: 'order',
    header: 'Order',
    render: (order) => (
      <span className="flex min-w-0 flex-col">
        <Link
          to={orderPath(order.order_id)}
          className={cn('truncate text-accent underline-offset-2 hover:underline', focusRing)}
        >
          {orderName(order)}
        </Link>
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>
          {order.customer_name || 'No customer named'}
        </span>
      </span>
    ),
  },
  { key: 'due', header: 'Delivery day', render: (order) => dueText(order.due) },
  {
    key: 'risk',
    header: 'Standing',
    render: (order) => {
      const copy = riskCopy(order);
      return (
        <span className="inline-flex flex-wrap items-center gap-1.5">
          <Chip tone={copy.tone} icon={null}>
            {copy.label}
          </Chip>
          {!order.unfilled && order.covered_on && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Stock by {dayLongLabel(order.covered_on)}
            </span>
          )}
        </span>
      );
    },
  },
  {
    key: 'lines',
    header: 'Lines short',
    align: 'right',
    render: (order) => (
      <span className="erp-num">
        {formatCount(order.short_lines)} of {formatCount(order.lines)}
      </span>
    ),
  },
  {
    key: 'short',
    header: 'Units short',
    align: 'right',
    render: (order) => <span className="erp-num">{formatQuantity(order.short)}</span>,
  },
];

const TIMELINE_COLUMNS: readonly DataTableColumn<PromiseDay>[] = [
  { key: 'day', header: 'Day', render: (row) => dayLongLabel(row.day) },
  {
    key: 'receipts',
    header: 'Arriving',
    align: 'right',
    render: (row) => (
      <span className="erp-num">{row.receipts ? formatQuantity(row.receipts) : '—'}</span>
    ),
  },
  {
    key: 'demand',
    header: 'Orders due',
    align: 'right',
    render: (row) => (
      <span className="erp-num">{row.demand ? formatQuantity(row.demand) : '—'}</span>
    ),
  },
  {
    key: 'balance',
    header: 'Left',
    align: 'right',
    render: (row) => (
      <span className={cn('erp-num', row.balance < 0 ? 'font-semibold text-bad' : 'text-ink')}>
        {row.balance < 0 ? '−' : ''}
        {formatQuantity(Math.abs(row.balance))}
      </span>
    ),
  },
  {
    key: 'promisable',
    header: 'Free to promise',
    align: 'right',
    render: (row) => <span className="erp-num">{formatQuantity(row.promisable)}</span>,
  },
];

const SHORTFALL_COLUMNS: readonly DataTableColumn<PromiseShortfall>[] = [
  {
    key: 'order',
    header: 'Order',
    render: (line) => (
      <span className="flex min-w-0 flex-col">
        <Link
          to={orderPath(line.order_id)}
          className={cn('truncate text-accent underline-offset-2 hover:underline', focusRing)}
        >
          {orderName(line)}
        </Link>
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>
          {[line.customer_name, dueText(line.due)].filter(Boolean).join(' · ')}
        </span>
      </span>
    ),
  },
  {
    key: 'short',
    header: 'Short',
    align: 'right',
    render: (line) => (
      <span className="erp-num">
        {formatQuantity(line.short)} of {formatQuantity(line.quantity)}
      </span>
    ),
  },
  {
    key: 'covered',
    header: 'Stock by',
    render: (line) =>
      line.covered_on ? (
        dayLongLabel(line.covered_on)
      ) : (
        <span className="text-bad">Nothing on order</span>
      ),
  },
];

function Fact({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-edge py-1.5 last:border-b-0">
      <dt className={cn(chromeText.sm, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>{value}</dd>
    </div>
  );
}

/**
 * Order promising (`getOrderPromising`): the open sales orders that stock and
 * the purchase orders on their way cannot fill on their delivery day, and for
 * each product what is still free to promise and from when. Nothing is
 * reserved or changed from here.
 */
export default function OrderPromisingPage() {
  const [open, setOpen] = useQueryParam('product', '');
  const [orderQuery, setOrderQuery] = useQueryText('orderQuery');
  const [productQuery, setProductQuery] = useQueryText('productQuery');
  const [unfilled, setUnfilled] = useQueryParam('unfilled', '');
  const [shortOnly, setShortOnly] = useQueryParam('short', '');
  const resource = useErpResource('entity:SalesOrder:promising', (signal) =>
    fetchOrderPromising(signal),
  );
  const promising = resource.data;
  const summary = promising?.summary;
  const error = resource.lastError || resource.error;
  const openProduct = promising?.products.find((product) => product.product_id === open);
  const stale = Boolean(promising?.incomplete || error);
  const byOrder = useMemo(() => shortProductsByOrder(promising?.products ?? []), [promising]);
  const orderTerm = orderQuery.trim().toLowerCase();
  const productTerm = productQuery.trim().toLowerCase();
  const orderRows = (promising?.orders ?? []).filter(
    (order) =>
      (unfilled !== '1' || order.unfilled) &&
      (!orderTerm ||
        [order.number, order.customer_name].some((value) =>
          value.toLowerCase().includes(orderTerm),
        )),
  );
  const productRows = (promising?.products ?? []).filter(
    (product) =>
      (shortOnly !== '1' || product.short > 0) &&
      (!productTerm ||
        [product.name, product.sku].some((value) => value.toLowerCase().includes(productTerm))),
  );
  const openDetails = (product: PromisedProduct) => {
    setOpen(product.product_id, { push: true });
  };
  const orderColumns: readonly DataTableColumn<OrderAtRisk>[] = [
    ...ORDER_COLUMNS,
    {
      key: 'products',
      header: 'Products short',
      render: (order) => {
        const products = byOrder.get(order.order_id) ?? [];
        return (
          <div className="flex flex-col items-start gap-1">
            {products.map((product) => (
              <Btn
                key={product.product_id}
                size="xs"
                variant="quiet"
                onClick={() => openDetails(product)}
              >
                {productName(product)}
              </Btn>
            ))}
            {products.length < order.short_lines && (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                Some products are outside this list.
              </span>
            )}
          </div>
        );
      },
    },
  ];

  const productColumns: readonly DataTableColumn<PromisedProduct>[] = [
    {
      key: 'product',
      header: 'Product',
      render: (product) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">{productName(product)}</span>
          {product.sku && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>{product.sku}</span>
          )}
        </span>
      ),
    },
    {
      key: 'standing',
      header: 'Standing',
      render: (product) => {
        const copy = productCopy(product);
        return (
          <Chip tone={copy.tone} icon={null}>
            {copy.label}
          </Chip>
        );
      },
    },
    {
      key: 'available',
      header: 'In stock',
      align: 'right',
      render: (product) => <span className="erp-num">{formatQuantity(product.available)}</span>,
    },
    {
      key: 'committed',
      header: 'On open orders',
      align: 'right',
      render: (product) => <span className="erp-num">{formatQuantity(product.committed)}</span>,
    },
    {
      key: 'incoming',
      header: 'Arriving',
      align: 'right',
      render: (product) => <span className="erp-num">{formatQuantity(product.incoming)}</span>,
    },
    {
      key: 'promisable',
      header: 'Free to promise now',
      align: 'right',
      render: (product) => (
        <span className="erp-num">{formatQuantity(product.promisable_now)}</span>
      ),
    },
    {
      key: 'short',
      header: 'Short',
      align: 'right',
      render: (product) => (
        <span className={cn('erp-num', product.short > 0 ? 'font-semibold text-bad' : 'text-ink3')}>
          {product.short > 0 ? formatQuantity(product.short) : '—'}
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      size="full"
      icon={PackageSearchIcon}
      eyebrow="Sales"
      title="Order promising"
      description="Which open orders stock cannot fill on their day, and what is free to promise."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        {error && !promising && (
          <LoadFailed
            title="Could not work out the promises"
            error={error}
            onRetry={resource.reload}
          />
        )}
        {error && promising && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not refresh ({error}). These are the figures from before.
          </p>
        )}
        {promising?.incomplete && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            There are more open orders than one run reads: some are not counted here.
          </p>
        )}
        {promising && open && !openProduct && (
          <p className={cn(chromeText.sm, 'text-ink2')}>
            This product is outside the current list of open orders.{' '}
            <Btn size="xs" variant="quiet" onClick={() => setOpen(null)}>
              Clear product
            </Btn>
          </p>
        )}
        {(promising || resource.loading) && (
          <KpiRow label="Promising summary">
            {summary ? (
              <>
                <StatTile
                  label="Orders at risk"
                  value={formatCount(summary.orders_at_risk)}
                  hint={`Of ${formatCount(summary.open_orders)} open orders with products`}
                  tone={summary.orders_at_risk ? 'bad' : 'good'}
                  icon={CalendarClockIcon}
                />
                <StatTile
                  label="Units short"
                  value={formatQuantity(summary.units_short)}
                  hint="On the day the orders are due"
                  tone={summary.units_short ? 'warn' : 'neutral'}
                  icon={PackageXIcon}
                />
                <StatTile
                  label="Products short"
                  value={formatCount(summary.products_short)}
                  hint={`Of ${formatCount(summary.products)} on open orders`}
                  tone={summary.products_short ? 'warn' : 'neutral'}
                  icon={PackageSearchIcon}
                />
                <StatTile
                  label="Open orders"
                  value={formatCount(summary.open_orders)}
                  hint="Confirmed or in progress, not yet invoiced"
                  icon={ShoppingCartIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {promising && (
          <>
            <ErpPanel
              title="Orders that will not be filled on their day"
              collapsible={false}
              count={orderRows.length}
              actions={
                <div className="flex flex-wrap items-center gap-2">
                  <SearchField
                    value={orderQuery}
                    onChange={setOrderQuery}
                    label="Search orders at risk"
                    placeholder="Order or customer"
                    className="w-52 max-w-full"
                  />
                  <ErpSwitch
                    label="Uncovered orders only"
                    checked={unfilled === '1'}
                    onChange={(on) => setUnfilled(on ? '1' : null)}
                  />
                </div>
              }
            >
              <DataTable
                label="Orders at risk, the earliest delivery day first"
                columns={orderColumns}
                rows={orderRows}
                rowKey={orderKey}
                empty={
                  orderTerm || unfilled === '1'
                    ? noMatchesEmpty({
                        query: orderQuery,
                        onClear: () => {
                          setOrderQuery('');
                          setUnfilled(null);
                        },
                      })
                    : {
                        icon: <CircleCheckIcon />,
                        title: promising.incomplete
                          ? 'No shortages in the orders checked'
                          : 'Every open order can be filled on its day',
                        hint: promising.incomplete
                          ? 'Some open orders are outside this run.'
                          : 'Stock, and the purchase orders with an expected day, cover them all.',
                      }
                }
              />
            </ErpPanel>
            <ErpPanel
              title="Products on open orders"
              collapsible={false}
              count={productRows.length}
              actions={
                <div className="flex flex-wrap items-center gap-2">
                  <SearchField
                    value={productQuery}
                    onChange={setProductQuery}
                    label="Search products on open orders"
                    placeholder="Product or SKU"
                    className="w-52 max-w-full"
                  />
                  <ErpSwitch
                    label="Short products only"
                    checked={shortOnly === '1'}
                    onChange={(on) => setShortOnly(on ? '1' : null)}
                  />
                </div>
              }
            >
              <DataTable
                label="Products on open orders, those short first"
                columns={productColumns}
                rows={productRows}
                rowKey={productKey}
                onRowActivate={openDetails}
                activeKey={open ?? undefined}
                empty={
                  productTerm || shortOnly === '1'
                    ? noMatchesEmpty({
                        query: productQuery,
                        onClear: () => {
                          setProductQuery('');
                          setShortOnly(null);
                        },
                      })
                    : {
                        icon: <ShoppingCartIcon />,
                        title: 'No open orders for products',
                        hint: 'Confirmed sales orders appear here until they are invoiced.',
                      }
                }
              />
              <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
                {promising.truncated ? 'Showing what most needs a look. ' : ''}A product is counted
                across all warehouses. Orders are filled in the order they fall due; only purchase
                orders already sent to the supplier, with an expected day that has not passed, count
                as arriving.
              </p>
            </ErpPanel>
          </>
        )}
      </ErpStack>
      <Sheet
        size="lg"
        open={openProduct !== undefined}
        onClose={() => setOpen(null)}
        title={openProduct ? productName(openProduct) : ''}
        subtitle={openProduct ? productCopy(openProduct).label : undefined}
      >
        {openProduct && (
          <div className="flex flex-col gap-3 p-4">
            {supplyNotes(openProduct, formatQuantity).map((note) => (
              <p key={note} className={cn(chromeText.sm, 'm-0 text-warn')}>
                {note}
              </p>
            ))}
            <dl className="m-0">
              <Fact label="In stock, not set aside" value={formatQuantity(openProduct.available)} />
              <Fact label="On open orders" value={formatQuantity(openProduct.committed)} />
              <Fact label="Arriving on dated orders" value={formatQuantity(openProduct.incoming)} />
              <Fact
                label="Free to promise now"
                value={formatQuantity(openProduct.promisable_now)}
              />
            </dl>
            <PromiseCalculator
              key={openProduct.product_id}
              asOf={promising?.as_of ?? ''}
              timeline={openProduct.timeline}
              stale={stale}
            />
            {openProduct.shortfalls.length > 0 && (
              <DataTable
                label="Orders this product falls short on"
                columns={SHORTFALL_COLUMNS}
                rows={openProduct.shortfalls}
                rowKey={shortfallKey}
                empty={{ icon: <CircleCheckIcon />, title: 'No order falls short' }}
              />
            )}
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              Stock checked on {dayLongLabel(promising?.as_of ?? '')}
            </p>
            <DataTable
              label="Stock day by day"
              columns={TIMELINE_COLUMNS}
              rows={openProduct.timeline}
              rowKey={dayKey}
              empty={{ icon: <CalendarClockIcon />, title: 'Nothing changes' }}
            />
          </div>
        )}
      </Sheet>
    </ErpPage>
  );
}
