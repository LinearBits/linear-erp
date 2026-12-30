import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangleIcon, ClipboardPlusIcon, PackageCheckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { formatCount, formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { Segments } from '@erp/components/Segments';
import {
  isOutOfStock,
  lowStockKey,
  shortBy,
  type LowStockItem,
  type LowStockResponse,
} from '../lib/lowStock';

const LIMIT = 500;

type View = 'products' | 'items';
const VIEW_VALUES: readonly View[] = ['products', 'items'];

const SORT_KEYS = {
  name: (item: LowStockItem) => `${item.name} ${item.variant_name ?? ''}`,
  sku: (item: LowStockItem) => item.sku,
  on_hand: (item: LowStockItem) => item.on_hand,
  threshold: (item: LowStockItem) => item.threshold,
  short: shortBy,
  warehouse: (item: LowStockItem) => item.warehouse_name ?? '',
  suggested: (item: LowStockItem) => item.suggested_quantity ?? 0,
};

const NAME_COLUMN: DataTableColumn<LowStockItem> = {
  key: 'name',
  sortable: true,
  header: 'Item',
  render: (item) => (
    <span className="text-ink">
      {item.name}
      {item.variant_name && <span className="text-ink3"> · {item.variant_name}</span>}
    </span>
  ),
};

/** A product row names its lowest item and how many more of its items are low. */
const PRODUCT_COLUMN: DataTableColumn<LowStockItem> = {
  key: 'name',
  sortable: true,
  header: 'Product',
  render: (item) => {
    const more = (item.low_items ?? 1) - 1;
    return (
      <span className="text-ink">
        {item.name}
        {item.variant_name && <span className="text-ink3"> · {item.variant_name}</span>}
        {more > 0 && (
          <span className="text-ink3">{` and ${formatCount(more)} more ${more === 1 ? 'item' : 'items'} low`}</span>
        )}
      </span>
    );
  },
};

const STOCK_COLUMNS: readonly DataTableColumn<LowStockItem>[] = [
  {
    key: 'sku',
    header: 'SKU',
    sortable: true,
    render: (item) => item.sku || <span className="text-ink3">—</span>,
  },
  {
    key: 'on_hand',
    sortable: true,
    header: 'On hand',
    align: 'right',
    render: (item) => (
      <Chip tone={isOutOfStock(item) ? 'bad' : 'warn'} icon={null} mono>
        {isOutOfStock(item) ? 'Out of stock' : formatQuantity(item.on_hand)}
      </Chip>
    ),
  },
  {
    key: 'threshold',
    sortable: true,
    header: 'Reorder at',
    align: 'right',
    render: (item) => <span className="erp-num">{formatQuantity(item.threshold)}</span>,
  },
  {
    key: 'warehouse',
    sortable: true,
    header: 'Where',
    render: (item) =>
      item.warehouse_name || <span className="text-ink3">All warehouses together</span>,
  },
  {
    key: 'short',
    sortable: true,
    header: 'Short by',
    align: 'right',
    render: (item) => <span className="erp-num">{formatQuantity(shortBy(item))}</span>,
  },
];

const PRODUCT_COLUMNS = [PRODUCT_COLUMN, ...STOCK_COLUMNS];
const ITEM_COLUMNS = [NAME_COLUMN, ...STOCK_COLUMNS];

/** The answer of the company's own reorder rule: only a company with one gets it. */
const RULE_COLUMN: DataTableColumn<LowStockItem> = {
  key: 'suggested',
  sortable: true,
  header: 'To order',
  align: 'right',
  render: (item) => (
    <span className="inline-flex items-center gap-1.5">
      {item.priority && item.priority !== 'normal' && (
        <Chip tone={item.priority === 'urgent' ? 'bad' : 'muted'} icon={null}>
          {humanize(item.priority)}
        </Chip>
      )}
      <span className="erp-num">
        {item.suggested_quantity == null ? '—' : formatQuantity(item.suggested_quantity)}
      </span>
    </span>
  ),
};

/** The rows listed (by product, the figure the dashboard and reports show) and the other count. */
function countLine(view: View, data: LowStockResponse, shown: number): string {
  const products = data.product_count ?? (view === 'products' ? (data.count ?? shown) : undefined);
  const items = data.item_count ?? (view === 'items' ? (data.count ?? shown) : undefined);
  const rows = (view === 'products' ? products : items) ?? shown;
  const head =
    view === 'products'
      ? `${formatCount(rows)} ${rows === 1 ? 'product has' : 'products have'} stock at or below the reorder level`
      : `${formatCount(rows)} ${rows === 1 ? 'item is' : 'items are'} at or below the reorder level`;
  const other =
    view === 'products'
      ? items !== undefined && items !== rows
        ? ` (${formatCount(items)} ${items === 1 ? 'item' : 'items'})`
        : ''
      : products !== undefined
        ? ` in ${formatCount(products)} ${products === 1 ? 'product' : 'products'}`
        : '';
  const cut = rows > shown ? `; the first ${formatCount(shown)} are shown` : '';
  return `${head}${other}${cut}.`;
}

/**
 * Low-stock alerts (linear-erp `LowStockAlertManager`): every product with a
 * sellable item at or below its reorder level (the count the dashboard and
 * reports show), or each of those items.
 */
export default function LowStockPage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const [outOnly, setOutOnly] = useScreenPref<boolean>('outOnly', false);
  const [view, setView] = useScreenPref<View>('view', 'products', { allowed: VIEW_VALUES });
  const byProduct = view === 'products';
  const [query, setQuery] = useQueryText('q');
  const [warehouse, setWarehouse] = useQueryParam('warehouse', '');
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || warehouse);
  const [sort, setSort] = useState<string | undefined>(undefined);
  const resource = useErpResource(`entity:StockLevel:low-stock:${view}`, (signal) =>
    callErpFunction<LowStockResponse>(
      'getLowStockItems',
      { limit: LIMIT, by_product: byProduct },
      signal,
    ),
  );
  const items = useMemo(() => resource.data?.items ?? [], [resource.data]);
  const out = useMemo(() => items.filter(isOutOfStock), [items]);
  const warehouses = useMemo(() => {
    const names = new Map<string, string>();
    for (const item of items) {
      if (item.warehouse_id) names.set(item.warehouse_id, item.warehouse_name || item.warehouse_id);
    }
    return [...names].sort((a, b) => a[1].localeCompare(b[1]));
  }, [items]);
  const rows = useMemo(() => {
    const matches = (outOnly ? out : items).filter((item) => {
      if (warehouse && item.warehouse_id !== warehouse) return false;
      return (
        !term ||
        [item.name, item.sku, item.variant_name].some((value) =>
          value?.toLowerCase().includes(term),
        )
      );
    });
    return sortRowsBy(matches, sort, SORT_KEYS);
  }, [outOnly, out, items, sort, term, warehouse]);
  const openItem = can('product:view')
    ? (item: LowStockItem) => void navigate(erpModulePath('catalog', `products/${item.product_id}`))
    : undefined;
  const { activeKey } = useListCursor(rows, lowStockKey, { onOpen: openItem });
  const columns = useMemo(() => {
    const own = byProduct ? PRODUCT_COLUMNS : ITEM_COLUMNS;
    return items.some((item) => item.suggested_quantity != null || item.priority)
      ? [...own, RULE_COLUMN]
      : own;
  }, [byProduct, items]);
  const count = resource.data?.count ?? items.length;
  const truncated = count > items.length;
  const noun = byProduct ? 'product' : 'item';
  const viewOptions = [
    { value: 'products' as const, label: 'By product', count: resource.data?.product_count },
    { value: 'items' as const, label: 'By item', count: resource.data?.item_count },
  ];

  return (
    <ErpPage
      size="default"
      icon={AlertTriangleIcon}
      eyebrow="Inventory"
      title="Low stock"
      description="Products with a sellable item at or below its reorder level, over every warehouse or in one with a level of its own. Set levels on the product."
      actions={
        <>
          {can('purchaseorder:create') && (
            <ButtonLink
              to={erpModulePath('purchasing', 'reorder')}
              icon={<ClipboardPlusIcon className="size-3.5" />}
            >
              Draft purchase orders
            </ButtonLink>
          )}
          {!can('purchaseorder:create') && can('purchaserequest:create') && (
            <ButtonLink
              to={erpModulePath('purchasing', 'new-request')}
              icon={<ClipboardPlusIcon className="size-3.5" />}
            >
              Ask for stock
            </ButtonLink>
          )}
          <ScheduleReportLink report="low_stock" />
          <RefreshButton
            loading={resource.loading}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Low stock view"
          sticky
          print="params"
          start={
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
              <Segments
                label="Show"
                options={viewOptions}
                value={view}
                onChange={(next) => {
                  setView(next);
                  setWarehouse('');
                }}
              />
              {resource.data && count > 0 && (
                <p className={cn(chromeText.sm, 'text-ink2')} aria-live="polite">
                  {countLine(view, resource.data, items.length)}
                </p>
              )}
            </div>
          }
          end={
            <ErpSwitch
              label="Only out of stock"
              hint={
                resource.data
                  ? truncated
                    ? `${formatCount(out.length)} of the first ${formatCount(items.length)} with nothing on hand`
                    : `${formatCount(out.length)} with nothing on hand`
                  : undefined
              }
              checked={outOnly}
              onChange={setOutOnly}
            />
          }
        />
        {resource.data && items.length > 0 && (
          <ErpToolbar
            label="Find low stock"
            start={
              <>
                <SearchField
                  label="Search low stock"
                  placeholder="Name, variant or SKU"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  className="w-56 max-w-full"
                  slashFocus
                />
                {(warehouses.length > 0 || warehouse) && (
                  <select
                    aria-label="Low stock warehouse"
                    value={warehouse}
                    onChange={(event) => setWarehouse(event.target.value)}
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                  >
                    <option value="">All locations</option>
                    {warehouses.map(([id, name]) => (
                      <option key={id} value={id}>
                        {name}
                      </option>
                    ))}
                    {warehouse && !warehouses.some(([id]) => id === warehouse) && (
                      <option value={warehouse}>Selected warehouse</option>
                    )}
                  </select>
                )}
                {(filtered || outOnly) && (
                  <span role="status" className={cn(chromeText.sm, 'text-ink3')}>
                    {formatCount(rows.length)} of {formatCount(items.length)} shown
                  </span>
                )}
              </>
            }
            end={
              <ReportCsvButton
                title="Low stock"
                label="Download low stock"
                csvOnly
                disabled={!rows.length || resource.loading || Boolean(resource.error)}
                header={[
                  'Product',
                  'Variant',
                  'SKU',
                  'Where',
                  'On hand',
                  'Reorder at',
                  'Short by',
                  'To order',
                  'Priority',
                ]}
                rows={() =>
                  rows.map((item) => [
                    item.name,
                    item.variant_name,
                    item.sku,
                    item.warehouse_name || 'All warehouses together',
                    item.on_hand,
                    item.threshold,
                    shortBy(item),
                    item.suggested_quantity,
                    item.priority,
                  ])
                }
              />
            }
          />
        )}
        {resource.error && resource.data && (
          <InlineLoadFailed
            quiet
            what="low stock"
            error={resource.error}
            onRetry={resource.reload}
            retryLabel="Retry"
          />
        )}
        {resource.error && !resource.data ? (
          <LoadFailed
            title="Could not load low stock"
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : (
          <DataTable
            label={byProduct ? 'Low stock products' : 'Low stock items'}
            columns={columns}
            rows={rows}
            rowKey={lowStockKey}
            loading={resource.loading && !resource.data}
            sort={sort}
            onSort={setSort}
            onRowActivate={openItem}
            activeKey={activeKey}
            empty={
              filtered && items.length > 0
                ? {
                    icon: <AlertTriangleIcon />,
                    title: 'No matching low stock',
                    hint: 'Try another name, SKU or location.',
                    action: (
                      <Btn
                        variant="quiet"
                        onClick={() => {
                          setQuery('');
                          setWarehouse('');
                          setOutOnly(false);
                        }}
                      >
                        Clear filters
                      </Btn>
                    ),
                  }
                : outOnly && items.length > 0
                  ? {
                      icon: <PackageCheckIcon />,
                      title: 'Nothing is out of stock',
                      hint: `Every low ${noun} still has some on hand.`,
                      action: (
                        <Btn variant="quiet" onClick={() => setOutOnly(false)}>
                          {`Show every low ${noun}`}
                        </Btn>
                      ),
                    }
                  : {
                      icon: <PackageCheckIcon />,
                      title: 'Nothing is running low',
                      hint: 'Every tracked item is above its reorder level.',
                    }
            }
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
