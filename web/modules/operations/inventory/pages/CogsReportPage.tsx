import { useDeferredValue, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { PackageSearchIcon, TrendingUpIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import {
  countOf,
  currencyMinorUnits,
  formatChange,
  formatCount,
  formatMoney,
  formatPercent,
  formatQuantity,
} from '@erp/kit/format';
import { dayRangeLabel } from '@erp/kit/days';
import { sortRowsBy } from '@erp/kit/sort';
import { plural } from '@/lib/utils/plural';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { useCogsPeriod } from '../hooks/useCogsPeriod';
import {
  COGS_RANGES,
  COGS_FILTERS,
  cogsByCategory,
  filterCogs,
  normalizeCogs,
  previousCogsPeriod,
  summarizeCogs,
  type CogsFilter,
  type CogsRow,
} from '../lib/cogs';

const SORT_KEYS = {
  name: (r: CogsRow) => r.name,
  category: (r: CogsRow) => r.category,
  units: (r: CogsRow) => r.units,
  avg: (r: CogsRow) => (r.units === 0 ? null : r.avgUnitCost),
  cogs: (r: CogsRow) => r.cogs,
};

function useCogsReport(period: { readonly from: string; readonly to: string } | null) {
  return useReviewResource(
    period ? `entity:StockMovement:cogs:${period.from}:${period.to}` : null,
    async (signal) =>
      normalizeCogs(
        await callErpFunction<unknown>(
          'getCOGSReport',
          {
            ...(period?.from ? { date_from: period.from } : {}),
            ...(period?.to ? { date_to: period.to } : {}),
          },
          signal,
        ),
      ),
  );
}

/**
 * `/erp/inventory/cogs`: cost of goods sold per product over company days,
 * at the cost each sale was relieved at (linear-erp `COGSReportContent`,
 * inventory `getCOGSReport`).
 */
export default function CogsReportPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const { range, setRange, period, badPeriod, invalidDay, periodLabel, draft, setDraft } =
    useCogsPeriod();
  const [query, setQuery] = useQueryText('q');
  const [category, setCategory] = useQueryParam('category', '');
  const [kind, setKind] = useQueryParam<CogsFilter>('kind', '', {
    allowed: COGS_FILTERS.map((f) => f.value),
  });
  const [compare, setCompare] = useQueryParam('compare', '', { allowed: ['previous'] });
  const previous = badPeriod ? null : previousCogsPeriod(period);
  const searched = query.trim();
  const deferredQuery = useDeferredValue(query);
  const [sort, setSort] = useState<string | undefined>(undefined);
  const clearFilters = () => {
    setQuery('');
    setCategory(null);
    setKind(null);
  };

  const report = useCogsReport(badPeriod ? null : period);
  const prior = useCogsReport(compare === 'previous' ? previous : null);
  const error = report.lastError || report.error;
  const data = badPeriod ? undefined : report.data;
  const categories = useMemo(() => cogsByCategory(data?.rows ?? [], decimals), [data, decimals]);
  const filtered = useMemo(
    () => filterCogs(data?.rows ?? [], { query: deferredQuery, category, kind }),
    [data, deferredQuery, category, kind],
  );
  const rows = useMemo(() => sortRowsBy(filtered, sort, SORT_KEYS), [filtered, sort]);
  const summary = useMemo(() => summarizeCogs(filtered, decimals), [filtered, decimals]);
  const money = (value: number) => formatMoney(value, currency);
  const canShowShares =
    data && data.total > 0 && !data.truncated && categories.every((c) => c.cogs >= 0);
  const hasFilters = Boolean(deferredQuery.trim() || category || kind);
  const total = data && !hasFilters ? data.total : summary.cogs;

  const applyCustom = () => setRange('custom');

  const columns: DataTableColumn<CogsRow>[] = [
    {
      key: 'name',
      sortable: true,
      header: 'Product',
      render: (r) => (
        <span className="flex min-w-[9rem] flex-col">
          {can('product:view') && r.productId ? (
            <Link
              to={erpModulePath('catalog', `products/${r.productId}`)}
              className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
            >
              {r.name}
            </Link>
          ) : (
            <span className="truncate font-medium text-ink">{r.name}</span>
          )}
          {r.sku && <span className={cn(chromeText.xs, 'font-mono text-ink3')}>{r.sku}</span>}
        </span>
      ),
    },
    { key: 'category', header: 'Category', sortable: true, render: (r) => r.category },
    {
      key: 'units',
      sortable: true,
      header: 'Units sold',
      align: 'right',
      render: (r) => <span className="erp-num">{formatQuantity(r.units)}</span>,
    },
    {
      key: 'avg',
      sortable: true,
      header: 'Avg unit cost',
      align: 'right',
      render: (r) => <span className="erp-num">{r.units === 0 ? '—' : money(r.avgUnitCost)}</span>,
    },
    {
      key: 'cogs',
      sortable: true,
      header: 'COGS',
      align: 'right',
      render: (r) => <span className="erp-num font-medium text-ink">{money(r.cogs)}</span>,
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={TrendingUpIcon}
      eyebrow="Inventory"
      title="Cost of goods sold"
      description="What the goods you sold cost you, per product, at the cost each sale took them out of stock. Returns and voided sales are netted off."
      actions={
        <RefreshButton
          loading={report.loading || prior.loading}
          onClick={() => {
            report.reload();
            if (previous && compare === 'previous') prior.reload();
          }}
          updatedAt={report.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Report period"
          print="params"
          start={
            <>
              <Segments
                label="Period"
                options={[...COGS_RANGES, { value: 'custom' as const, label: 'Custom' }]}
                value={range}
                onChange={setRange}
              />
              {range === 'custom' && (
                <form
                  className="flex flex-wrap items-center gap-2"
                  onSubmit={(e) => {
                    e.preventDefault();
                    applyCustom();
                  }}
                >
                  <label className="flex items-center gap-1.5">
                    <span className={cn(chromeText.xs, 'text-ink3')}>From</span>
                    <TextInput
                      type="date"
                      value={draft.from}
                      max={draft.to || undefined}
                      onChange={(e) => setDraft((d) => ({ ...d, from: e.target.value }))}
                    />
                  </label>
                  <label className="flex items-center gap-1.5">
                    <span className={cn(chromeText.xs, 'text-ink3')}>To</span>
                    <TextInput
                      type="date"
                      value={draft.to}
                      min={draft.from || undefined}
                      onChange={(e) => setDraft((d) => ({ ...d, to: e.target.value }))}
                    />
                  </label>
                  <Btn type="submit" variant="primary" size="xs">
                    Apply
                  </Btn>
                </form>
              )}
            </>
          }
          end={
            <>
              {previous && (
                <ErpSwitch
                  label="Compare previous period"
                  checked={compare === 'previous'}
                  onChange={(checked) => setCompare(checked ? 'previous' : null)}
                />
              )}
              <span className={cn(chromeText.xs, 'text-ink3')}>{periodLabel}</span>
            </>
          }
        />

        {badPeriod && (
          <ErpFormError>
            {invalidDay
              ? 'Enter valid dates for the report.'
              : 'The start date is after the end date.'}
          </ErpFormError>
        )}
        {data?.truncated && (
          <p className={cn(chromeText.xs, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}>
            The period total includes all products. Product and category details cover only the
            largest {formatCount(data.rows.length)} by COGS. Narrow the dates for the rest.
          </p>
        )}
        {!badPeriod && error && data && (
          <InlineLoadFailed
            quiet
            what="cost of goods sold"
            error={error}
            onRetry={report.reload}
            retryLabel="Retry"
          />
        )}
        {badPeriod ? null : error && !data ? (
          <LoadFailed
            title="Could not load cost of goods sold"
            error={error}
            onRetry={report.reload}
          />
        ) : !data ? (
          <KpiStripSkeleton />
        ) : (
          <KpiRow label="Cost of goods sold" busy={report.loading}>
            <StatTile
              label={hasFilters ? 'Filtered COGS' : 'Cost of goods sold'}
              value={money(total)}
              hint={hasFilters ? `Period total ${money(data.total)}` : periodLabel}
            />
            <StatTile
              label="Units sold"
              value={formatQuantity(summary.units)}
              hint={data.truncated ? 'Shown products only' : 'Net of returns'}
            />
            <StatTile
              label="Products"
              value={formatCount(summary.products)}
              hint={data.truncated ? 'Shown products only' : 'With net activity'}
            />
            <StatTile
              label="Average unit cost"
              value={summary.units !== 0 ? money(summary.avgUnitCost) : '—'}
              hint={
                summary.units === 0
                  ? 'No net units'
                  : data.truncated
                    ? 'Shown products only'
                    : 'Across every unit'
              }
            />
          </KpiRow>
        )}

        {previous && compare === 'previous' && data && !error && (
          <PeriodComparison
            current={data.total}
            prior={prior}
            period={previous}
            currency={currency}
          />
        )}
        <SplitView
          inspectorTitle="By category"
          width="20rem"
          inspectorResetKeys={[period.from, period.to]}
          inspector={
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              {badPeriod ? (
                <EmptyState title="Fix the dates to see the categories" />
              ) : error && !data ? (
                <LoadFailed
                  title="Could not load cost of goods sold"
                  error={error}
                  onRetry={report.reload}
                  bare
                  quiet
                />
              ) : !data ? (
                <Skeleton className="h-40" />
              ) : categories.length === 0 ? (
                <EmptyState title="No sales in this period" />
              ) : (
                <ol aria-label="Cost of goods sold by category" className="flex flex-col gap-1">
                  {categories.slice(0, 8).map((c) => (
                    <li key={c.name}>
                      <button
                        tabIndex={0}
                        type="button"
                        aria-pressed={category === c.name}
                        onClick={() => setCategory(category === c.name ? null : c.name)}
                        className={cn(
                          focusRing,
                          chromeText.sm,
                          'flex w-full flex-wrap items-baseline justify-between gap-1 rounded px-2 py-1.5 text-start hover:bg-panel2 aria-pressed:bg-panel2',
                        )}
                      >
                        <span className="min-w-0 break-words">{c.name}</span>
                        <span className="erp-num">{money(c.cogs)}</span>
                        <span className={cn(chromeText.xs, 'w-full text-ink3')}>
                          {formatQuantity(c.units)} {plural(c.units, 'unit')} ·{' '}
                          {countOf(c.products, 'product')}
                          {canShowShares &&
                            ` · ${formatPercent((c.cogs / data.total) * 100)} of period`}
                        </span>
                      </button>
                    </li>
                  ))}
                </ol>
              )}
            </div>
          }
        >
          <ErpStack tight>
            <ErpToolbar
              label="Product filters"
              sticky
              print="params"
              start={
                <>
                  <SearchField
                    value={query}
                    onChange={setQuery}
                    label="Search products"
                    printLabel="Search"
                    placeholder="Product or SKU"
                    className="flex-1 sm:max-w-64"
                    slashFocus
                  />
                  <label>
                    <span className="sr-only">Category</span>
                    <select
                      className={cn(INPUT_CLS, 'w-auto max-w-56')}
                      value={category}
                      onChange={(e) => setCategory(e.target.value)}
                    >
                      <option value="">All categories</option>
                      {category && !categories.some((c) => c.name === category) && (
                        <option value={category}>{category}</option>
                      )}
                      {categories.map((c) => (
                        <option key={c.name} value={c.name}>
                          {c.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  <select
                    aria-label="Product activity"
                    className={cn(INPUT_CLS, 'w-auto max-w-56')}
                    value={kind}
                    onChange={(event) => {
                      const next = COGS_FILTERS.find(
                        (option) => option.value === event.target.value,
                      );
                      if (next) setKind(next.value);
                    }}
                  >
                    {COGS_FILTERS.map((option) => (
                      <option value={option.value} key={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </>
              }
              end={
                can('inventory_reports:export') ? (
                  <ReportCsvButton
                    title="Cost of goods sold"
                    label="Export CSV"
                    accessibleLabel="Export CSV"
                    fileName="cost-of-goods-sold.csv"
                    header={[
                      'SKU',
                      'Product',
                      'Category',
                      'Units sold',
                      'Average unit cost',
                      'COGS',
                    ]}
                    rows={() =>
                      rows.map((r) => [
                        r.sku,
                        r.name,
                        r.category,
                        r.units,
                        r.units === 0 ? '' : r.avgUnitCost,
                        r.cogs,
                      ])
                    }
                    disabled={
                      rows.length === 0 ||
                      data?.truncated === true ||
                      Boolean(error) ||
                      report.loading ||
                      report.previous ||
                      deferredQuery !== query
                    }
                    tooltip={
                      data?.truncated
                        ? 'The report hit its row limit; narrow the dates to export.'
                        : undefined
                    }
                  />
                ) : undefined
              }
            />
            <p className={cn(chromeText.xs, 'hidden text-ink2 print:block')}>
              {countOf(rows.length, 'product')}
            </p>
            <DataTable
              label="Cost of goods sold by product"
              columns={columns}
              rows={rows}
              sort={sort}
              onSort={setSort}
              rowKey={(r, i) => r.productId || `${r.name}-${i}`}
              loading={report.loading && !data}
              failed={Boolean(error && !data) || badPeriod}
              footer={
                <tr>
                  <th
                    scope="row"
                    colSpan={2}
                    className={cn(chromeText.xs, 'text-start font-medium text-ink3')}
                  >
                    Total shown
                  </th>
                  <td className="erp-num">{formatQuantity(summary.units)}</td>
                  <td />
                  <td className="erp-num font-semibold text-ink">{money(summary.cogs)}</td>
                </tr>
              }
              empty={
                hasFilters && data?.rows.length
                  ? noMatchesEmpty({
                      query: searched,
                      onClear: clearFilters,
                      title: searched ? `No product matches “${searched}”` : 'No product matches',
                      hint: 'Clear the product filters.',
                    })
                  : {
                      icon: <PackageSearchIcon />,
                      title: 'Nothing sold in this period',
                      hint: 'Sales at the till or on invoices show here with their cost.',
                    }
              }
            />
          </ErpStack>
        </SplitView>
      </ErpStack>
    </ErpPage>
  );
}

function PeriodComparison({
  current,
  prior,
  period,
  currency,
}: {
  readonly current: number;
  readonly prior: ReturnType<typeof useCogsReport>;
  readonly period: { readonly from: string; readonly to: string };
  readonly currency: string | undefined;
}) {
  const error = prior.lastError || prior.error;
  if (error)
    return (
      <InlineLoadFailed
        quiet
        what="previous period"
        error={error}
        onRetry={prior.reload}
        retryLabel="Retry"
      />
    );
  if (!prior.data || prior.loading)
    return <Skeleton className="h-10" ariaLabel="Loading previous period" />;
  const previous = prior.data.total;
  const change = current - previous;
  return (
    <p
      className={cn(chromeText.sm, 'm-0 rounded border border-edge bg-panel2 px-3 py-2 text-ink2')}
    >
      All products · Previous period ({dayRangeLabel(period.from, period.to)}){' '}
      {formatMoney(previous, currency)}
      {' · '}Change {formatMoney(change, currency)}
      {previous > 0 && ` (${formatChange((change / previous) * 100)})`}
    </p>
  );
}
