import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CalculatorIcon, PackageSearchIcon, XIcon, ListFilterIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  INPUT_CLS,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayMediumLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { plural } from '@/lib/utils/plural';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  countByStatus,
  filterValuation,
  needsCost,
  normalizeClosingValuation,
  normalizeValuation,
  valuationMethodLabel,
  valueByWarehouse,
  type ClosingValuation,
  type ValuationReport,
  type ValuationRow,
} from '../lib/valuation';
import { ClosingStockValue } from './ClosingStockValue';

const STATUS_CHIP: Record<
  ValuationRow['status'],
  { label: string; tone: 'good' | 'warn' | 'bad' }
> = {
  valued: { label: 'Valued', tone: 'good' },
  no_cost: { label: 'No cost', tone: 'warn' },
  negative: { label: 'Negative stock', tone: 'bad' },
};
const STATUSES: readonly ('' | ValuationRow['status'])[] = ['', 'valued', 'no_cost', 'negative'];
const quantityFormat = new Intl.NumberFormat(undefined, { maximumFractionDigits: 4 });
const SORT_KEYS = {
  product: (r: ValuationRow) => r.productName,
  warehouse: (r: ValuationRow) => r.warehouseName,
  status: (r: ValuationRow) => STATUS_CHIP[r.status].label,
  quantity: (r: ValuationRow) => r.quantity,
  unitCost: (r: ValuationRow) => r.unitCost,
  value: (r: ValuationRow) => r.value,
};

/**
 * `/erp/inventory/valuation`: stock on hand in each warehouse at the costing
 * method COGS posts with, now (reports `getInventoryValuation`) or as it stood
 * when a day ended (inventory `getStockValueAsOf`).
 */
export default function ValuationReportPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const canOpenProduct = can('product:view');
  const [query, setQuery] = useQueryText('q');
  const [warehouseId, setWarehouseId] = useQueryParam('warehouse', '');
  const [status, setStatus] = useQueryParam<'' | ValuationRow['status']>('status', '', {
    allowed: STATUSES,
  });
  const [productId, setProduct] = useQueryParam('product', '');
  const [issue, setIssue] = useQueryParam<string>('issue', '', {
    allowed: ['', 'deleted', 'cost', 'review'],
  });
  const [sort, setSort] = useQueryParam('sort', '');
  const filter = useMemo(
    () => ({ query, warehouseId, status, productId, issue }),
    [query, warehouseId, status, productId, issue],
  );
  const clearFilters = () => {
    setQuery('');
    setWarehouseId(null);
    setStatus(null);
    setProduct(null);
    setIssue(null);
  };
  const today = localIsoDay();
  const [rawDay, setDay] = useQueryParam('as_of', '');
  const day = isIsoDay(rawDay) && rawDay <= today ? rawDay : '';
  const invalidDay = Boolean(rawDay && !day);
  const report = useReviewResource<ValuationReport & Partial<ClosingValuation>>(
    invalidDay
      ? null
      : day
        ? `entity:StockMovement:valuation:${day}`
        : 'entity:StockLevel:valuation',
    async (signal) =>
      day
        ? normalizeClosingValuation(
            await callErpFunction<unknown>('getStockValueAsOf', { as_of: day }, signal),
          )
        : normalizeValuation(await callErpFunction<unknown>('getInventoryValuation', {}, signal)),
  );
  const data = invalidDay ? undefined : report.data;
  const closing = data?.closing;
  const filteredRows = useMemo(
    () => (data ? filterValuation(data.rows, filter) : []),
    [data, filter],
  );
  const rows = useMemo(() => sortRowsBy(filteredRows, sort, SORT_KEYS), [filteredRows, sort]);
  const byWarehouse = useMemo(() => (data ? valueByWarehouse(data.rows) : []), [data]);
  const counts = useMemo(() => countByStatus(data?.rows ?? []), [data]);
  const money = (value: number) => formatMoney(value, currency);
  const unitPrice = useMemo(
    () =>
      new Intl.NumberFormat(undefined, {
        ...(/^[A-Z]{3}$/i.test(currency ?? '') ? { style: 'currency', currency } : {}),
        maximumFractionDigits: 4,
      }),
    [currency],
  );
  const peak = Math.max(1, ...byWarehouse.map((w) => w.value));
  const filteredValue = useMemo(() => rows.reduce((s, r) => s + r.value, 0), [rows]);
  const filtered = Boolean(query || warehouseId || status || productId || issue);
  const missing = data?.rows.filter(needsCost).length ?? 0;
  const deleted = data?.rows.filter((r) => r.deleted).length ?? 0;
  const productName = productId && data?.rows.find((r) => r.productId === productId)?.productName;
  const warehouseName = warehouseId
    ? (byWarehouse.find((w) => w.id === warehouseId)?.name ?? '')
    : '';
  const searched = query.trim();
  const focusProduct = (id: string) => {
    setQuery('');
    setWarehouseId(null);
    setStatus(null);
    setIssue(null);
    setProduct(id);
  };

  const columns: DataTableColumn<ValuationRow>[] = [
    {
      key: 'product',
      sortable: true,
      header: 'Product',
      render: (r) => (
        <div className="flex items-center gap-1">
          {r.deleted ? (
            <span className="font-medium text-ink">
              {r.productName} <span className="font-normal text-ink3">(deleted)</span>
            </span>
          ) : canOpenProduct && r.productId ? (
            <Link
              to={erpModulePath('catalog', `products/${r.productId}`)}
              className={cn(focusRing, 'font-medium text-ink hover:underline')}
            >
              {r.productName}
            </Link>
          ) : (
            <span className="font-medium text-ink">{r.productName}</span>
          )}
          {!productId && r.productId && (
            <Btn
              variant="ghost"
              size="xs"
              aria-label={`Show ${r.productName} across warehouses`}
              icon={<ListFilterIcon className="size-3.5" />}
              onClick={() => focusProduct(r.productId)}
            />
          )}
        </div>
      ),
    },
    { key: 'warehouse', header: 'Warehouse', sortable: true, render: (r) => r.warehouseName },
    {
      key: 'status',
      sortable: true,
      header: 'Status',
      render: (r) => (
        <Chip tone={STATUS_CHIP[r.status].tone} icon={null}>
          {STATUS_CHIP[r.status].label}
        </Chip>
      ),
    },
    {
      key: 'quantity',
      sortable: true,
      header: 'On hand',
      align: 'right',
      render: (r) => <span className="erp-num">{quantityFormat.format(r.quantity)}</span>,
    },
    {
      key: 'unitCost',
      sortable: true,
      header: 'Unit cost',
      align: 'right',
      render: (r) => (
        <span className="erp-num">{needsCost(r) ? 'Unknown' : unitPrice.format(r.unitCost)}</span>
      ),
    },
    {
      key: 'value',
      sortable: true,
      header: 'Value',
      align: 'right',
      render: (r) => <span className="erp-num font-medium text-ink">{money(r.value)}</span>,
    },
  ];

  const statusOptions = [
    { value: '' as const, label: 'All', count: data?.rows.length },
    { value: 'valued' as const, label: 'Valued', tone: 'good' as const, count: counts.valued },
    { value: 'no_cost' as const, label: 'No cost', tone: 'warn' as const, count: counts.no_cost },
    { value: 'negative' as const, label: 'Negative', tone: 'bad' as const, count: counts.negative },
  ];

  return (
    <ErpPage
      size="large"
      icon={CalculatorIcon}
      eyebrow="Inventory"
      title="Stock valuation"
      description="Stock on hand in each warehouse, valued at the costing method your cost of goods sold posts with."
      actions={
        <>
          <ScheduleReportLink report="inventory_valuation" />
          <RefreshButton
            loading={report.loading}
            onClick={report.reload}
            updatedAt={report.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Valuation day"
          align="end"
          print="params"
          start={
            <>
              <Field
                label="At the end of"
                dense
                className="w-40"
                error={invalidDay ? 'Choose a valid date through today.' : undefined}
              >
                <TextInput
                  type="date"
                  value={day}
                  max={today}
                  onChange={(e) => setDay(e.target.value || null)}
                />
              </Field>
              {day && (
                <>
                  <Btn
                    variant="quiet"
                    size="sm"
                    disabled={!isIsoDay(addDays(day, -1))}
                    onClick={() => setDay(addDays(day, -1))}
                  >
                    Previous day
                  </Btn>
                  <Btn
                    variant="quiet"
                    size="sm"
                    disabled={day >= today}
                    onClick={() => setDay(addDays(day, 1))}
                  >
                    Next day
                  </Btn>
                </>
              )}
              {rawDay ? (
                <Btn variant="quiet" size="sm" onClick={() => setDay(null)}>
                  Show stock now
                </Btn>
              ) : (
                <p className={cn(chromeText.xs, 'mb-1.5 text-ink3')}>
                  Showing stock as it is now. Choose a day to see its closing value.
                </p>
              )}
            </>
          }
        />
        {data?.incomplete && (
          <p className={cn(chromeText.xs, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}>
            Part of the stock could not be valued just now; the total may be short.
          </p>
        )}
        {report.error && data && (
          <InlineLoadFailed
            quiet
            what="the valuation"
            error={report.error}
            onRetry={report.reload}
            retryLabel="Retry"
          />
        )}
        {invalidDay ? null : report.error && !data ? (
          <LoadFailed
            title="Could not load the valuation"
            error={report.error}
            onRetry={report.reload}
          />
        ) : !data ? (
          <KpiStripSkeleton />
        ) : (
          <KpiRow label="Valuation" busy={report.loading}>
            <StatTile
              label="Stock value"
              value={money(data.total)}
              hint={
                closing
                  ? `In warehouses, ${dayMediumLabel(day)}`
                  : valuationMethodLabel(data.method)
              }
            />
            <StatTile
              label="Stock lines"
              value={formatCount(data.rows.length)}
              hint={countOf(byWarehouse.length, 'warehouse')}
            />
            <StatTile
              label="Without a cost"
              value={formatCount(missing)}
              hint="Counted at zero until costed"
              tone={missing > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="Negative stock"
              value={formatCount(counts.negative)}
              hint="Sold before it was received"
              tone={counts.negative > 0 ? 'bad' : 'neutral'}
            />
          </KpiRow>
        )}

        {closing && data && (
          <ClosingStockValue closing={closing} inWarehouses={data.total} currency={currency} />
        )}

        {!invalidDay && (
          <SplitView
            inspectorTitle="By warehouse"
            width="20rem"
            inspector={
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                {report.error && !data ? (
                  <LoadFailed
                    title="Could not load the valuation"
                    error={report.error}
                    onRetry={report.reload}
                    bare
                    quiet
                  />
                ) : !data ? (
                  <Skeleton className="h-32" />
                ) : byWarehouse.length === 0 ? (
                  <EmptyState title={day ? 'No stock on this day' : 'No stock to value yet'} />
                ) : (
                  <ul className="flex flex-col gap-1" aria-label="Stock value by warehouse">
                    {byWarehouse.map((w) => {
                      const active = warehouseId === w.id;
                      return (
                        <li key={w.id}>
                          <button
                            tabIndex={0}
                            type="button"
                            aria-pressed={active}
                            onClick={() => setWarehouseId(active ? '' : w.id)}
                            className={cn(
                              focusRing,
                              'w-full rounded-[var(--radius)] px-2 py-1.5 text-start hover:bg-panel2',
                              active && 'bg-[var(--eh-soft,var(--surface-2))]',
                            )}
                          >
                            <span className="flex min-w-0 items-baseline gap-2">
                              <span
                                className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}
                              >
                                {w.name}
                              </span>
                              <span
                                className={cn(
                                  chromeText.sm,
                                  'erp-num shrink-0 font-medium text-ink',
                                )}
                              >
                                {money(w.value)}
                              </span>
                            </span>
                            <span
                              aria-hidden="true"
                              className="mt-1 block h-1 overflow-hidden rounded-full bg-panel2"
                            >
                              <span
                                className="block h-full rounded-full bg-[linear-gradient(90deg,var(--eh,var(--accent)),var(--eh-2,var(--accent)))]"
                                style={{ width: `${(Math.max(0, w.value) / peak) * 100}%` }}
                              />
                            </span>
                            <span className={cn(chromeText.xs, 'mt-1 block text-ink3')}>
                              {`${quantityFormat.format(w.quantity)} ${plural(w.quantity, 'unit')} · ${countOf(w.lines, 'line')}`}
                            </span>
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </div>
            }
          >
            <ErpStack tight>
              <ErpToolbar
                label="Valuation filters"
                sticky
                print="params"
                start={
                  <>
                    <Segments
                      label="Status"
                      options={statusOptions}
                      value={status}
                      onChange={(next) => setStatus(next)}
                    />
                    <SearchField
                      value={query}
                      onChange={setQuery}
                      label="Search products"
                      printLabel="Search"
                      placeholder="Product or warehouse"
                      className="flex-1 sm:max-w-64"
                      slashFocus
                    />
                    <select
                      aria-label="Review stock"
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      value={issue}
                      onChange={(event) => setIssue(event.target.value)}
                    >
                      <option value="">All products</option>
                      <option value="review">Needs review</option>
                      <option value="cost">Missing costs ({missing})</option>
                      <option value="deleted">Deleted products ({deleted})</option>
                    </select>
                    {productId && (
                      <Btn variant="quiet" size="xs" onClick={() => setProduct(null)}>
                        All products · {productName || productId}
                      </Btn>
                    )}
                    {warehouseName && (
                      <Btn
                        variant="quiet"
                        size="xs"
                        aria-label={`Show every warehouse, not only ${warehouseName}`}
                        icon={<XIcon className="size-3.5" />}
                        onClick={() => setWarehouseId('')}
                      >
                        {warehouseName}
                      </Btn>
                    )}
                    {filtered && (
                      <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                        {`${countOf(rows.length, 'line')} · ${money(filteredValue)}`}
                      </span>
                    )}
                  </>
                }
                end={
                  can('inventory_reports:export') ? (
                    <ReportCsvButton
                      title={day ? `Stock valuation ${day}` : 'Stock valuation'}
                      label="Export CSV"
                      accessibleLabel="Export CSV"
                      fileName={day ? `stock-valuation-${day}.csv` : 'stock-valuation.csv'}
                      header={['Product', 'Warehouse', 'Status', 'On hand', 'Unit cost', 'Value']}
                      rows={() =>
                        rows.map((r) => [
                          r.productName,
                          r.warehouseName,
                          STATUS_CHIP[r.status].label,
                          r.quantity,
                          needsCost(r) ? '' : r.unitCost,
                          r.value,
                        ])
                      }
                      disabled={rows.length === 0}
                    />
                  ) : undefined
                }
              />
              <p className={cn(chromeText.xs, 'hidden text-ink2 print:block')}>
                {[
                  day ? `At the end of ${dayMediumLabel(day)}` : '',
                  data ? valuationMethodLabel(data.method) : '',
                  warehouseName || 'Every warehouse',
                  filtered ? '' : countOf(rows.length, 'line'),
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </p>
              <DataTable
                label="Stock valuation by product and warehouse"
                columns={columns}
                rows={rows}
                sort={sort || undefined}
                onSort={(next) => setSort(next || null)}
                rowKey={(r, i) => `${r.productId}:${r.warehouseId}:${i}`}
                loading={report.loading && !data}
                failed={report.error !== null && !data}
                footer={
                  <tr>
                    <th
                      scope="row"
                      colSpan={5}
                      className={cn(chromeText.xs, 'text-start font-medium text-ink3')}
                    >
                      Total shown
                    </th>
                    <td className="erp-num font-semibold text-ink">{money(filteredValue)}</td>
                  </tr>
                }
                empty={
                  filtered && data?.rows.length
                    ? noMatchesEmpty({
                        query: searched,
                        onClear: clearFilters,
                        title: searched
                          ? `No line matches “${searched}”`
                          : 'No line matches these filters',
                        hint: 'Clear a filter to see more.',
                      })
                    : {
                        icon: <PackageSearchIcon />,
                        title: day ? 'No stock on this day' : 'No stock to value yet',
                        hint: day
                          ? 'Nothing was in a warehouse when this day ended.'
                          : 'Receive goods or post opening stock to value it here.',
                      }
                }
              />
            </ErpStack>
          </SplitView>
        )}
      </ErpStack>
    </ErpPage>
  );
}
