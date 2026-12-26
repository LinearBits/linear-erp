import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, Table2Icon, WarehouseIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatQuantity, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { isBackendOn, str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import {
  ErpGrid,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { stockPath, WarehouseCard, type WarehouseRow } from '../components/WarehouseCard';
import { warehouseColumns } from '../components/warehouseColumns';
import { normalizeValuation, valueByWarehouse } from '../lib/valuation';
import { stockPerWarehouse } from '../lib/stockInsights';

const PAGES = 10;
const TYPE_LABEL: Record<string, string> = {
  main: 'Main warehouse',
  branch: 'Branch',
  outlet: 'Retail outlet',
  transit: 'Transit point',
  virtual: 'Virtual / dropship',
};

const VIEWS = ['cards', 'table'] as const;
type View = (typeof VIEWS)[number];
const VIEW_OPTIONS: readonly ViewToggleOption<View>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Table', icon: Table2Icon },
];
const SORT_KEYS = {
  name: (row: WarehouseRow) => row.name,
  value: (row: WarehouseRow) => row.value ?? 0,
  skus: (row: WarehouseRow) => row.stock?.skus ?? 0,
  units: (row: WarehouseRow) => row.units,
  share: (row: WarehouseRow) => row.share,
  reserved: (row: WarehouseRow) => row.stock?.reserved ?? 0,
  negative: (row: WarehouseRow) => row.stock?.negative ?? 0,
};

async function loadLevels(signal: AbortSignal) {
  const items: ErpRecord[] = [];
  let complete = true;
  for (let page = 1; page <= PAGES; page += 1) {
    const res = await listEntities('StockLevel', {
      page,
      size: 500,
      fields: [
        'id',
        'warehouse_id',
        'product_id',
        'product_variant_id',
        'quantity_on_hand',
        'quantity_reserved',
      ],
      signal,
    });
    items.push(...res.items);
    if (!res.hasMore || res.items.length === 0) break;
    if (page === PAGES) complete = false;
  }
  return { items, complete };
}

/**
 * `/erp/inventory/warehouse-overview`: every warehouse side by side
 * (linear-erp `WarehousesContent` / `WarehouseStockContent`): stock value at
 * cost (`getInventoryValuation`), SKUs and units held, what is reserved, and
 * each one's share of the company's stock. Warehouses carry no capacity, so
 * use is shown as share of units and the reserved share of what is held.
 */
export default function WarehouseOverviewPage() {
  const navigate = useNavigate();
  const can = useErpCan();
  const currency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const canValue = can('inventory_reports:view') && isBackendOn(enabled, 'reports');
  const canCreate = can('warehouse:create');
  const [view, setView] = useViewMode(VIEWS, 'cards');
  const [hideEmpty, setHideEmpty] = useScreenPref<boolean>('hideEmpty', false);
  const [sort, setSort] = useState<string | undefined>(undefined);
  const warehouses = useErpResource('entity:Warehouse:inventory-overview', (signal) =>
    listEntities('Warehouse', {
      size: 200,
      sort: 'name',
      fields: ['id', 'name', 'code', 'warehouse_type', 'city', 'is_active'],
      signal,
    }),
  );
  const levels = useErpResource('entity:StockLevel:inventory-warehouse-overview', loadLevels);
  const valuation = useErpResource(
    canValue ? 'entity:StockLevel:valuation' : null,
    async (signal) =>
      normalizeValuation(await callErpFunction<unknown>('getInventoryValuation', {}, signal)),
  );
  const stock = useMemo(() => stockPerWarehouse(levels.data?.items ?? []), [levels.data]);
  const values = useMemo(
    () => new Map(valueByWarehouse(valuation.data?.rows ?? []).map((w) => [w.id, w.value])),
    [valuation.data],
  );
  const totalUnits = useMemo(() => [...stock.values()].reduce((s, w) => s + w.units, 0), [stock]);
  const totalSkus = useMemo(
    () =>
      new Set(
        (levels.data?.items ?? [])
          .filter((r) => Number(r['quantity_on_hand']) > 0)
          .map((r) => `${str(r['product_id'])}|${str(r['product_variant_id'])}`),
      ).size,
    [levels.data],
  );
  const rows = useMemo<WarehouseRow[]>(
    () =>
      (warehouses.data?.items ?? [])
        .map((w) => {
          const id = String(w.id);
          const s = stock.get(id);
          const units = s?.units ?? 0;
          return {
            id,
            name: str(w['name']) || 'Warehouse',
            code: str(w['code']),
            place: [TYPE_LABEL[str(w['warehouse_type'])], str(w['city'])]
              .filter(Boolean)
              .join(' · '),
            active: w['is_active'] !== false,
            stock: s,
            units,
            share: totalUnits > 0 ? units / totalUnits : 0,
            reservedShare: units > 0 ? Math.min(1, (s?.reserved ?? 0) / units) : 0,
            value: values.get(id),
          };
        })
        .sort((a, b) => (b.value ?? 0) - (a.value ?? 0) || b.units - a.units),
    [warehouses.data, stock, values, totalUnits],
  );
  const empty = rows.filter((w) => w.units === 0).length;
  const loadingStock = !levels.data;
  const stockPending = levels.data ? null : levels.error ? '—' : '…';
  // Until the stock lines load every warehouse reads as empty, so nothing is hidden yet.
  const shown = hideEmpty && !loadingStock ? rows.filter((w) => w.units > 0) : rows;
  const tableRows = useMemo(() => sortRowsBy(shown, sort, SORT_KEYS), [shown, sort]);
  const totalValue = valuation.data?.total ?? 0;
  const valuing = canValue && !valuation.data && !valuation.error;
  const valueText = (row: WarehouseRow) =>
    row.value !== undefined ? formatMoney(row.value, currency, true) : valuing ? '…' : '—';
  const openRow = (row: WarehouseRow) => void navigate(stockPath(row.id));
  const { activeKey } = useListCursor(tableRows, (row) => row.id, {
    onOpen: openRow,
    enabled: view === 'table',
  });
  const staleError =
    (levels.data ? levels.error : null) ?? (warehouses.data ? warehouses.error : null);
  const shownUnits = shown.reduce((sum, row) => sum + row.units, 0);
  const shownReserved = shown.reduce((sum, row) => sum + (row.stock?.reserved ?? 0), 0);
  const shownValue = shown.every((row) => row.value === undefined)
    ? undefined
    : shown.reduce((sum, row) => sum + (row.value ?? 0), 0);

  const emptyAction = hideEmpty ? (
    <Btn variant="quiet" onClick={() => setHideEmpty(false)}>
      Show empty warehouses
    </Btn>
  ) : undefined;

  const columns = warehouseColumns(valueText, stockPending);

  return (
    <ErpPage
      size="large"
      icon={WarehouseIcon}
      eyebrow="Inventory"
      title="Warehouses at a glance"
      description="What each warehouse holds: value at cost, SKUs, units, and how much is already reserved for orders."
      actions={
        <RefreshButton
          loading={warehouses.loading || levels.loading}
          onClick={() => {
            warehouses.reload();
            levels.reload();
            valuation.reload();
          }}
          updatedAt={[warehouses.updatedAt, levels.updatedAt]}
        />
      }
    >
      <ErpStack>
        {levels.error && !levels.data ? (
          <LoadFailed
            title="Could not load the stock lines"
            error={levels.error}
            onRetry={levels.reload}
          />
        ) : warehouses.error && !warehouses.data ? null : !levels.data || !warehouses.data ? (
          <KpiStripSkeleton />
        ) : (
          <KpiRow label="All warehouses" busy={levels.loading || warehouses.loading}>
            <StatTile
              label="Warehouses"
              value={formatCount(rows.length)}
              hint={
                empty
                  ? `${formatCount(empty)} ${empty === 1 ? 'holds' : 'hold'} nothing`
                  : 'All hold stock'
              }
              to={erpModulePath('inventory', 'warehouses')}
            />
            <StatTile
              label="Stock value"
              value={valuation.data ? formatMoney(totalValue, currency) : valuing ? '…' : '—'}
              hint={canValue ? 'At cost' : 'Needs inventory reports access'}
              {...(canValue ? { to: erpModulePath('inventory', 'valuation') } : {})}
            />
            <StatTile
              label="SKUs in stock"
              value={formatCount(totalSkus)}
              hint="Products and variants"
            />
            <StatTile
              label="Units"
              value={formatQuantity(totalUnits)}
              hint="On hand, every warehouse"
            />
          </KpiRow>
        )}
        {staleError && (
          <InlineLoadFailed
            quiet
            what="the latest stock"
            error={staleError}
            onRetry={() => {
              warehouses.reload();
              levels.reload();
            }}
          />
        )}
        {valuation.error && !valuation.data && (
          <InlineLoadFailed
            what="the stock value"
            error={valuation.error}
            onRetry={valuation.reload}
            retryLabel="Retry"
          />
        )}
        {levels.data && !levels.data.complete && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {`Counted from the first ${countOf(levels.data.items.length, 'stock line')}.`}
          </p>
        )}
        {warehouses.error && !warehouses.data ? (
          <LoadFailed
            title="Could not load warehouses"
            error={warehouses.error}
            onRetry={warehouses.reload}
          />
        ) : !warehouses.data ? (
          <Skeleton className="h-48" />
        ) : rows.length === 0 ? (
          <FirstVisitOrArchived
            entity="Warehouse"
            scope="inventory-overview"
            plural="warehouses"
            icon={WarehouseIcon}
            listPath={erpModulePath('inventory', 'warehouses')}
            action={
              canCreate && (
                <NewButton
                  noun="warehouse"
                  to={`${erpModulePath('inventory', 'warehouses')}?new=1`}
                />
              )
            }
          >
            <EmptyStatePresentational
              icon={WarehouseIcon}
              title={canCreate ? 'Add your first warehouse' : 'No warehouses yet'}
              description={
                canCreate
                  ? 'Add the places stock is kept; each one is counted and valued here.'
                  : 'Each place stock is kept is counted and valued here once someone adds it.'
              }
            >
              {canCreate && (
                <NewButton
                  noun="warehouse"
                  to={`${erpModulePath('inventory', 'warehouses')}?new=1`}
                />
              )}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        ) : (
          <>
            <ErpToolbar
              label="Warehouse view"
              start={
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {shown.length < rows.length
                    ? showingOf(shown.length, rows.length, 'warehouse')
                    : `${countOf(rows.length, 'warehouse')}, by value`}
                </span>
              }
              end={
                <>
                  <ErpSwitch
                    label="Hide empty warehouses"
                    checked={hideEmpty}
                    onChange={setHideEmpty}
                  />
                  <ViewToggle
                    label="Show warehouses as"
                    options={VIEW_OPTIONS}
                    value={view}
                    onChange={setView}
                  />
                </>
              }
            />
            {view === 'table' ? (
              <DataTable
                label="Warehouses"
                columns={columns}
                rows={tableRows}
                rowKey={(row) => row.id}
                sort={sort}
                onSort={setSort}
                onRowActivate={openRow}
                activeKey={activeKey}
                footer={
                  shown.length > 1 ? (
                    <tr className="border-t border-edge bg-panel2">
                      <th
                        scope="row"
                        className={cn(chromeText.xs, 'text-start font-medium text-ink3')}
                      >
                        {shown.length < rows.length ? 'Shown' : 'All warehouses'}
                      </th>
                      <td className="erp-num font-semibold text-ink">
                        {shownValue !== undefined
                          ? formatMoney(shownValue, currency, true)
                          : valuing
                            ? '…'
                            : '—'}
                      </td>
                      <td />
                      <td className="erp-num font-semibold text-ink">
                        {stockPending ?? formatQuantity(shownUnits)}
                      </td>
                      <td />
                      <td className="erp-num font-medium text-ink2">
                        {stockPending ?? formatQuantity(shownReserved)}
                      </td>
                      <td />
                    </tr>
                  ) : undefined
                }
                empty={{
                  icon: <WarehouseIcon />,
                  title: 'Every warehouse is empty',
                  ...(emptyAction ? { action: emptyAction } : {}),
                }}
              />
            ) : shown.length === 0 ? (
              <EmptyState
                icon={<WarehouseIcon />}
                title="Every warehouse is empty"
                action={emptyAction}
              />
            ) : (
              <ErpGrid as="ul" min="18rem" label="Warehouses">
                {shown.map((row) => (
                  <WarehouseCard
                    key={row.id}
                    row={row}
                    valueText={valueText(row)}
                    stockPending={stockPending}
                    canCount={can('stockcount:create')}
                  />
                ))}
              </ErpGrid>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
