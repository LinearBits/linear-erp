import { useEffect, useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Grid3x3Icon, PackageSearchIcon, WarehouseIcon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  Pager,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { formatCount, formatQuantity, showingOf } from '@erp/kit/format';
import { HEALTH_LABEL, HEALTH_TONE, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { useIsNarrowViewport } from '@erp/components/MobileEntityCardList';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { CHIP_TONE } from '@erp/components/tones';
import { TextLink } from '../components/links';
import { refreshStock } from '../lib/fields';
import type { LowStockResponse } from '../lib/lowStock';
import {
  buildMatrixRows,
  columnTotals,
  filterRows,
  markListed,
  markLow,
  movementPath,
  type MatrixRow,
} from '../lib/matrix';
import { stockLevelsOf } from '../lib/stockReads';
import { StockMatrixReview } from './StockMatrixReview';

const PAGE_SIZE = 25;
const PRODUCT_FIELDS = ['id', 'name', 'sku', 'reorder_level', 'unit_of_measure'];
const TRACKED = { track_inventory: true };
const MODES = [
  { value: 'all', label: 'All items' },
  { value: 'low', label: 'Low or out', tone: 'warn' as const },
] as const;
type Mode = (typeof MODES)[number]['value'];
const MODE_VALUES: readonly Mode[] = MODES.map((m) => m.value);
const LAYOUTS = ['table', 'review'] as const;
type Layout = (typeof LAYOUTS)[number];

function cellClass(quantity: number | undefined): string {
  if (quantity === undefined) return 'text-ink3';
  if (quantity < 0) return 'font-medium text-bad';
  if (quantity === 0) return 'text-ink3';
  return 'text-ink';
}

/**
 * `/erp/inventory/matrix`: each tracked product's on-hand quantity in every
 * warehouse (linear-erp `WarehouseStockContent`, widened to all warehouses at
 * once), with items at or below their reorder level picked out.
 */
export default function StockMatrixPage() {
  const navigate = useNavigate();
  const can = useErpCan();
  const canOpenProduct = can('product:view');
  const canSeeMovements = can('stockmovement:view');
  const canCreateProduct = can('product:create');
  const narrow = useIsNarrowViewport();
  const [view, setView] = useQueryParam<Layout | ''>('view', '', { allowed: LAYOUTS });
  const layout = view || (narrow ? 'review' : 'table');
  const [mode, setMode] = useQueryParam<Mode>('mode', 'all', { allowed: MODE_VALUES });
  const [text, setText, applied] = useQueryText('q', { resets: ['page'] });
  const [pageParam, setPage] = useQueryParam('page', '');
  const [warehouse, setWarehouse] = useQueryParam('warehouse', '');
  const query = applied.trim();
  const search = text.trim();
  const requestedPage = Number(pageParam);
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0 ? requestedPage : 1;
  const [hideEmpty, setHideEmpty] = useScreenPref<boolean>('hideEmptyWarehouses', false);
  const typeSearch = (next: string) => {
    setText(next);
    if (pageParam && mode === 'low') setPage(null);
  };

  const warehouses = useReviewResource('entity:Warehouse:matrix', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Warehouse', {
          page,
          size,
          sort: 'name',
          filter: { is_active: true },
          fields: ['id', 'name', 'code'],
          signal,
        }),
      { maxPages: 5 },
    ),
  );

  // All items: one server page of tracked products. Low: every low product, paged here.
  const products = useReviewResource(
    `entity:Product:matrix:${mode}:${mode === 'all' ? `${query}:${page}` : ''}`,
    async (signal) => {
      if (mode === 'all') {
        const result = await listEntities('Product', {
          q: query,
          searchFields: ['name', 'sku', 'barcode'],
          page,
          size: PAGE_SIZE,
          sort: 'name',
          filter: TRACKED,
          fields: PRODUCT_FIELDS,
          signal,
        });
        return { items: result.items, total: result.total, lowCount: 0, low: undefined };
      }
      const low = await callErpFunction<LowStockResponse>(
        'getLowStockItems',
        { by_product: true, limit: 200 },
        signal,
      );
      const ids = [...new Set((low?.items ?? []).map((i) => i.product_id).filter(Boolean))];
      const items = await fetchEntitiesById('Product', ids, signal);
      const order = new Map(ids.map((id, i) => [id, i]));
      const sorted = [...items].sort(
        (a, b) => (order.get(String(a.id)) ?? 0) - (order.get(String(b.id)) ?? 0),
      );
      // count is every low product; the read returns the 200 lowest.
      return { items: sorted, total: sorted.length, lowCount: low?.count ?? sorted.length, low };
    },
  );

  const allIds = useMemo(
    () => (products.data?.items ?? []).map((p) => String(p.id)).filter(Boolean),
    [products.data],
  );
  const levels = useReviewResource(
    allIds.length ? `entity:StockLevel:matrix:${allIds.join(',')}` : null,
    (signal) => stockLevelsOf(allIds, signal),
  );

  // The read of the low stock page: both show the same answer.
  const listed = useReviewResource(
    mode === 'all' ? 'entity:StockLevel:low-stock:products' : null,
    (signal) =>
      callErpFunction<LowStockResponse>(
        'getLowStockItems',
        { limit: 500, by_product: true },
        signal,
      ),
  );

  const allRows = useMemo(() => {
    const rows = buildMatrixRows(
      products.data?.items ?? [],
      levels.data?.items ?? [],
      levels.data?.covered,
    );
    return mode === 'low'
      ? markLow(markListed(rows, products.data?.low))
      : markListed(rows, listed.lastError || listed.error ? undefined : listed.data);
  }, [products.data, levels.data, listed.data, listed.lastError, listed.error, mode]);
  const matched = useMemo(
    () => (mode === 'all' ? allRows : filterRows(allRows, search)),
    [allRows, mode, search],
  );
  const visible = useMemo(
    () => (mode === 'all' ? matched : matched.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE)),
    [matched, mode, page],
  );
  const total = mode === 'all' ? (products.data?.total ?? 0) : matched.length;
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  useEffect(() => {
    if (products.data && !products.loading && !products.error && !visible.length && page > pages) {
      setPage(pages > 1 ? String(pages) : null);
    }
  }, [products.data, products.loading, products.error, visible.length, page, pages, setPage]);

  const warehouseRows = useMemo(() => warehouses.data?.items ?? [], [warehouses.data]);
  const selected = warehouseRows.find((w) => String(w.id) === warehouse);
  const totals = useMemo(
    () =>
      columnTotals(
        visible,
        warehouseRows.map((w) => String(w.id)),
      ),
    [visible, warehouseRows],
  );
  // A warehouse holding none of the rows shown can be folded away; it still counts above.
  // Nothing is folded before the stock levels load, when every cell still reads as empty.
  const levelsLoaded = Boolean(levels.data);
  const partial = levels.data?.complete === false || visible.some((row) => !row.complete);
  const shownWarehouses = useMemo(
    () =>
      selected
        ? [selected]
        : hideEmpty && levelsLoaded && !partial && visible.length > 0
          ? warehouseRows.filter((w) =>
              visible.some((row) => (row.cells.get(String(w.id)) ?? 0) !== 0),
            )
          : warehouseRows,
    [selected, hideEmpty, levelsLoaded, partial, visible, warehouseRows],
  );
  const loading = products.loading || warehouses.loading || (allIds.length > 0 && levels.loading);
  const error =
    products.lastError ??
    products.error ??
    warehouses.lastError ??
    warehouses.error ??
    levels.lastError ??
    levels.error;
  const productPath = (id: string) => erpModulePath('catalog', `products/${id}`);
  const openRow = canOpenProduct
    ? (row: MatrixRow) => void navigate(productPath(row.id))
    : undefined;
  const { activeKey, setActiveKey } = useListCursor(visible, (row) => row.id, { onOpen: openRow });
  useEffect(() => {
    if (layout === 'review' && !activeKey && visible[0]) setActiveKey(visible[0].id);
  }, [layout, activeKey, visible, setActiveKey]);
  const filteredBy = mode === 'all' ? query : search;
  const limitedList =
    mode === 'all' &&
    (listed.lastError ||
      listed.error ||
      (listed.data?.count ?? 0) > (listed.data?.items?.length ?? 0));
  const firstVisit = mode === 'all' && !filteredBy && products.data?.total === 0;
  const clearFilters = () => {
    setText('');
    setMode(null);
    setPage(null);
  };

  const columns: DataTableColumn<MatrixRow>[] = [
    {
      key: 'name',
      header: 'Item',
      render: (row) => (
        <span className="flex min-w-[10rem] flex-col">
          {canOpenProduct ? (
            <Link
              to={productPath(row.id)}
              onClick={(e) => e.stopPropagation()}
              className={cn(
                focusRing,
                'truncate font-medium text-ink hover:text-[var(--eh-ink,var(--accent))] hover:underline',
              )}
            >
              {row.name}
            </Link>
          ) : (
            <span className="truncate font-medium text-ink">{row.name}</span>
          )}
          {(row.sku || row.unit) && (
            <span className={cn(chromeText.xs, 'font-mono text-ink3')}>
              {[row.sku, row.unit].filter(Boolean).join(' · ')}
            </span>
          )}
        </span>
      ),
    },
    ...shownWarehouses.map((w): DataTableColumn<MatrixRow> => ({
      key: `w:${String(w.id)}`,
      header: str(w['code']) || str(w['name']) || 'Warehouse',
      align: 'right',
      render: (row) => {
        if (!row.complete) return <span className="text-ink3">Unknown</span>;
        const quantity = row.cells.get(String(w.id));
        const amount = (
          <span className={cn('erp-num', cellClass(quantity))}>
            {quantity === undefined ? '—' : formatQuantity(quantity)}
          </span>
        );
        if (!canSeeMovements || quantity === undefined) return amount;
        return (
          <Link
            to={movementPath(row.id, String(w.id))}
            className={cn(focusRing, 'hover:underline')}
            aria-label={`Stock movements for ${row.name} at ${str(w['name']) || str(w['code'])}: ${formatQuantity(quantity)}`}
            onClick={(event) => event.stopPropagation()}
          >
            {amount}
          </Link>
        );
      },
    })),
    {
      key: 'total',
      header: selected ? 'All locations' : 'Total',
      align: 'right',
      render: (row) => (
        <span className="erp-num font-semibold text-ink">
          {row.complete ? formatQuantity(row.total) : 'Unknown'}
        </span>
      ),
    },
    {
      key: 'reorder',
      header: 'Reorder at',
      align: 'right',
      render: (row) =>
        row.reorderLevel > 0 ? (
          <span className="erp-num">{formatQuantity(row.reorderLevel)}</span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'health',
      header: 'Status',
      render: (row) => (
        <Chip tone={CHIP_TONE[row.complete ? HEALTH_TONE[row.health] : 'warn']} icon={null}>
          {row.complete ? HEALTH_LABEL[row.health] : 'Partial stock'}
        </Chip>
      ),
    },
  ];

  const mixedUnits = new Set(visible.map((row) => row.unit.trim().toLowerCase())).size > 1;
  const footer =
    visible.length > 0 && !partial && !mixedUnits ? (
      <tr className="border-t border-edge bg-panel2">
        <th scope="row" className={cn(chromeText.xs, 'text-start font-medium text-ink3')}>
          {mode === 'all' ? `This page (${formatCount(visible.length)})` : 'Shown'}
        </th>
        {shownWarehouses.map((w) => (
          <td key={String(w.id)} className="erp-num font-medium text-ink2">
            {formatQuantity(totals.get(String(w.id)) ?? 0)}
          </td>
        ))}
        <td className="erp-num font-semibold text-ink">
          {formatQuantity(visible.reduce((s, r) => s + r.total, 0))}
        </td>
        <td colSpan={2} />
      </tr>
    ) : undefined;

  return (
    <ErpPage
      size="full"
      icon={Grid3x3Icon}
      eyebrow="Inventory"
      title="Stock by warehouse"
      description="Compare on-hand stock by warehouse. Totals include all locations, even when you focus on one."
      actions={
        <RefreshButton
          loading={loading}
          onClick={() => {
            refreshStock();
            products.reload();
            warehouses.reload();
          }}
          updatedAt={
            allIds.length > 0
              ? [warehouses.updatedAt, products.updatedAt, levels.updatedAt]
              : [warehouses.updatedAt, products.updatedAt]
          }
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Stock matrix filters"
          sticky
          print="params"
          start={
            <>
              <Segments
                label="Show"
                options={MODES}
                value={mode}
                onChange={(next) => {
                  setMode(next);
                  if (pageParam) setPage(null);
                }}
              />
              <SearchField
                value={text}
                onChange={typeSearch}
                label="Search items"
                printLabel="Search"
                placeholder={mode === 'low' ? 'Name or SKU' : 'Name, SKU or barcode'}
                className="flex-1 sm:max-w-72"
                slashFocus
              />
            </>
          }
          end={
            <>
              <Segments<Layout>
                label="Stock layout"
                value={layout}
                options={[
                  { value: 'table', label: 'Matrix' },
                  { value: 'review', label: 'Review' },
                ]}
                onChange={(next) => setView(next, { push: true })}
              />
              {(warehouseRows.length > 1 || warehouse) && (
                <select
                  aria-label="Warehouse columns"
                  className={cn(INPUT_CLS, 'w-auto max-w-full')}
                  value={warehouse}
                  onChange={(event) => setWarehouse(event.target.value || null)}
                >
                  <option value="">All warehouses</option>
                  {warehouseRows.map((w) => (
                    <option key={String(w.id)} value={String(w.id)}>
                      {str(w['name']) || str(w['code']) || 'Warehouse'}
                    </option>
                  ))}
                  {warehouse && !selected && (
                    <option value={warehouse}>Unavailable warehouse</option>
                  )}
                </select>
              )}
              {!partial && !selected && (
                <ErpSwitch
                  label="Hide empty warehouses"
                  checked={hideEmpty}
                  onChange={setHideEmpty}
                />
              )}
              <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}>
                <WarehouseIcon aria-hidden="true" className="size-3.5" />
                {showingOf(
                  shownWarehouses.length,
                  warehouses.data?.total ?? warehouseRows.length,
                  'active warehouse',
                )}
              </span>
            </>
          }
        />

        {mode === 'low' && (products.data?.lowCount ?? 0) > (products.data?.items.length ?? 0) && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {`Showing the ${formatCount(products.data?.items.length ?? 0)} lowest of ${formatCount(products.data?.lowCount ?? 0)} low products. The low stock list has them all.`}
          </p>
        )}
        {limitedList && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            Low stock results are incomplete. Unlisted items use the product’s own reorder level.
          </p>
        )}
        {warehouse && !selected && warehouses.data && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            The selected warehouse is unavailable. Showing available warehouses.
          </p>
        )}
        {mixedUnits && !partial && layout === 'table' && (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Page totals are hidden because items use different units.
          </p>
        )}
        {warehouses.data?.truncated && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {`Only the first ${formatCount(warehouseRows.length)} warehouses by name have columns.`}
          </p>
        )}
        {partial && (
          <p
            role="status"
            className={cn(
              chromeText.xs,
              'rounded-[var(--radius)] border border-edge bg-panel2 p-3 text-warn',
            )}
          >
            Only part of the stock data loaded. Quantities for items with incomplete records are
            unknown.{' '}
            {selected ? 'Totals include all locations.' : 'All available locations are shown.'}
          </p>
        )}

        <p className={cn(chromeText.xs, 'hidden text-ink2 print:block')}>
          {showingOf(visible.length, total, 'item')}
        </p>
        {error ? (
          <LoadFailed
            title="Could not load stock"
            error={error}
            onRetry={() => {
              warehouses.reload();
              products.reload();
              levels.reload();
            }}
          />
        ) : loading &&
          (!warehouses.data || !products.data || (allIds.length > 0 && !levelsLoaded)) ? (
          <div
            role="status"
            aria-label="Loading stock levels"
            className="grid gap-2"
            aria-busy="true"
          >
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-2/3" />
          </div>
        ) : firstVisit ? (
          <FirstVisitOrArchived
            entity="Product"
            scope="stock-matrix"
            filter={TRACKED}
            plural="tracked products"
            icon={PackageSearchIcon}
            listPath={canOpenProduct ? erpModulePath('catalog', 'products') : undefined}
            action={
              canCreateProduct && (
                <NewButton noun="product" to={`${erpModulePath('catalog', 'products')}?new=1`} />
              )
            }
          >
            <EmptyStatePresentational
              icon={PackageSearchIcon}
              title={canCreateProduct ? 'Add a product that tracks stock' : 'No tracked items yet'}
              description="Each product that tracks stock shows here with what every warehouse holds of it."
            >
              {canCreateProduct ? (
                <NewButton noun="product" to={`${erpModulePath('catalog', 'products')}?new=1`} />
              ) : canOpenProduct ? (
                <TextLink to={erpModulePath('catalog', 'products')} size="sm">
                  Products
                </TextLink>
              ) : null}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        ) : layout === 'review' && visible.length > 0 ? (
          <StockMatrixReview
            rows={visible}
            warehouses={shownWarehouses}
            activeId={activeKey}
            onSelect={setActiveKey}
            productPath={canOpenProduct ? productPath : undefined}
            canSeeMovements={canSeeMovements}
            hiddenEmpty={!partial && hideEmpty && warehouseRows.length > 0}
          />
        ) : (
          <DataTable
            label="Stock on hand by item and warehouse"
            columns={columns}
            rows={visible}
            rowKey={(row) => row.id}
            loading={loading}
            onRowActivate={openRow}
            activeKey={activeKey}
            footer={footer}
            empty={
              filteredBy
                ? noMatchesEmpty({
                    query: filteredBy,
                    onClear: clearFilters,
                    title: `${mode === 'low' ? 'No low item matches' : 'No item matches'} “${filteredBy}”`,
                    hint:
                      mode === 'low' ? 'Search by name or SKU.' : 'Search by name, SKU or barcode.',
                  })
                : mode === 'low'
                  ? {
                      icon: <PackageSearchIcon />,
                      title: 'Nothing is running low',
                      hint: 'Every tracked item is above its reorder level.',
                    }
                  : { icon: <PackageSearchIcon />, title: 'No items on this page' }
            }
          />
        )}

        {pages > 1 && (
          <ErpToolbar
            label="Pages"
            end={
              <>
                <span className={cn(chromeText.xs, 'self-center text-ink3')}>
                  {showingOf(visible.length, total, 'item')}
                </span>
                <Pager
                  page={page - 1}
                  pageCount={pages}
                  onPageChange={(next) => setPage(next > 0 ? String(next + 1) : null)}
                />
              </>
            }
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
