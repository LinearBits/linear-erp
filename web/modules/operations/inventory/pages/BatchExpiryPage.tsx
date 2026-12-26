import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { CalendarClockIcon, PackageCheckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, dayShortLabel, localIsoDay, addDays } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatQuantity, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { str, num } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { plural } from '@/lib/utils/plural';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { CHIP_TONE } from '@erp/components/tones';
import {
  daysUntil,
  EXPIRY_WINDOWS,
  expiryTimeline,
  expiryTotals,
  expiryWindow,
  inWindow,
  type ExpiryWindow,
} from '../lib/stockInsights';
import { TextLink } from '../components/links';
import { batchPlaces, unitsPerPlace } from '../lib/batchReads';
import { recordsById } from '../lib/stockNames';

const PAGES = 4;
const SHOWN = 200;
const WINDOW_TONE = new Map(EXPIRY_WINDOWS.map((w) => [w.value, CHIP_TONE[w.tone]]));
const expiresFirst = (a: ErpRecord, b: ErpRecord) =>
  (str(a['expiry_date']) || '9999').localeCompare(str(b['expiry_date']) || '9999');

async function loadBatches(signal: AbortSignal) {
  const items: ErpRecord[] = [];
  let complete = true;
  for (let page = 1; page <= PAGES; page += 1) {
    const res = await listEntities('Batch', {
      page,
      size: 500,
      // Soonest expiry first: what a cut-off list leaves out expires last.
      sort: 'expiry_date',
      filter: { status: { $in: ['active', 'on_hold'] } },
      fields: ['id', 'batch_number', 'product_id', 'quantity', 'expiry_date', 'status'],
      signal,
    });
    items.push(...res.items);
    if (!res.hasMore || res.items.length === 0) break;
    if (page === PAGES) complete = false;
  }
  const [names, places] = await Promise.all([
    recordsById(
      'Product',
      items.map((b) => str(b['product_id'])),
      ['id', 'name', 'sku'],
      signal,
    ),
    batchPlaces(
      items.map((b) => String(b.id)),
      signal,
    ),
  ]);
  return { items, complete, names, places };
}

const FILTERS = [
  { value: 'soon', label: 'Expired or within 30 days' },
  { value: '', label: 'All batches' },
  ...EXPIRY_WINDOWS.map((w) => ({ value: w.value, label: w.label, tone: w.tone })),
];
const FILTER_VALUES: readonly string[] = FILTERS.map((f) => f.value);

/**
 * `/erp/inventory/expiry`: batches by expiry (linear-erp
 * `BatchTrackingContent`): what has expired and what expires this week,
 * month and quarter, the units expiring week by week, and the batches to
 * act on first. Only batches holding stock count.
 */
export default function BatchExpiryPage() {
  const navigate = useNavigate();
  const [filter, setWindow] = useQueryParam<string>('window', 'soon', {
    allowed: FILTER_VALUES,
    keepEmpty: true,
  });
  const today = localIsoDay();
  const [sort, setSort] = useState<string | undefined>(undefined);
  const data = useErpResource('entity:Batch:inventory-expiry', loadBatches);
  const [warehouseId, setWarehouseId] = useQueryParam('warehouse', '');
  const showAll = () => {
    setWindow('');
    setWarehouseId(null);
  };
  const placesOf = useMemo(
    () =>
      new Map([...(data.data?.places ?? [])].map(([id, at]) => [id, unitsPerPlace(at)] as const)),
    [data.data],
  );
  const warehouses = useMemo(
    () =>
      [...new Map([...placesOf.values()].flat().map((p) => [p.id, p.name] as const))]
        .filter(([id]) => id)
        .sort((a, b) => a[1].localeCompare(b[1])),
    [placesOf],
  );
  // With a warehouse chosen, a batch counts what that warehouse holds of it.
  const batches = useMemo(
    () =>
      (data.data?.items ?? [])
        .map((b) =>
          warehouseId
            ? {
                ...b,
                quantity:
                  placesOf.get(String(b.id))?.find((p) => p.id === warehouseId)?.quantity ?? 0,
              }
            : b,
        )
        .filter((b) => num(b['quantity']) > 0),
    [data.data, placesOf, warehouseId],
  );
  const totals = useMemo(() => expiryTotals(batches, today), [batches, today]);
  const weeks = useMemo(() => expiryTimeline(batches, today, 12), [batches, today]);
  const peak = Math.max(1, ...weeks.map((w) => w.quantity));
  const names = data.data?.names;
  const nameOf = (b: ErpRecord) => str(names?.get(str(b['product_id']))?.['name']) || 'Product';
  const rows = useMemo(() => {
    const due = batches
      .filter((b) => inWindow(expiryWindow(b['expiry_date'], today), filter))
      .sort(expiresFirst);
    return sortRowsBy(due, sort, {
      batch_number: (b) => str(b['batch_number']),
      product: (b) => str(names?.get(str(b['product_id']))?.['name']),
      quantity: (b) => num(b['quantity']),
      expiry_date: (b) => str(b['expiry_date']) || '9999',
    });
  }, [batches, today, filter, sort, names]);
  const shownRows = useMemo(() => rows.slice(0, SHOWN), [rows]);
  const openBatch = (b: ErpRecord) =>
    void navigate(
      `${erpModulePath('inventory', 'batches')}?record=${encodeURIComponent(String(b.id))}`,
    );
  const { activeKey } = useListCursor(shownRows, (b) => String(b.id), { onOpen: openBatch });
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'batch_number',
      sortable: true,
      header: 'Batch',
      render: (b) => (
        <span className="flex flex-wrap items-center gap-1.5">
          <span className="font-mono text-ink">{str(b['batch_number']) || '—'}</span>
          {str(b['status']) === 'on_hold' && (
            <Chip tone="bad" icon={null}>
              On hold
            </Chip>
          )}
        </span>
      ),
    },
    {
      key: 'product',
      sortable: true,
      header: 'Product',
      render: (b) => (
        <Link
          to={erpModulePath('catalog', `products/${str(b['product_id'])}`)}
          onClick={(e) => e.stopPropagation()}
          className={cn(focusRing, 'text-ink hover:underline')}
        >
          {nameOf(b)}
        </Link>
      ),
    },
    {
      key: 'quantity',
      sortable: true,
      header: 'On hand',
      align: 'right',
      render: (b) => <span className="erp-num">{formatQuantity(num(b['quantity']))}</span>,
    },
    {
      key: 'where',
      header: 'Where',
      render: (b) => {
        const places = placesOf.get(String(b.id)) ?? [];
        if (places.length === 0) return <span className="text-ink3">Between warehouses</span>;
        return places.length === 1
          ? places[0]?.name
          : places.map((p) => `${p.name} ${formatQuantity(p.quantity)}`).join(', ');
      },
    },
    {
      key: 'expiry_date',
      sortable: true,
      header: 'Expires',
      render: (b) => {
        const days = daysUntil(b['expiry_date'], today);
        if (days === null) return <span className="text-ink3">No date</span>;
        const span: ExpiryWindow = expiryWindow(b['expiry_date'], today);
        return (
          <span className="flex flex-wrap items-center gap-1.5">
            <Timestamp value={str(b['expiry_date'])} show="day" className="tabular-nums" />
            <Chip tone={WINDOW_TONE.get(span) ?? 'default'} icon={null}>
              {days < 0
                ? `${countOf(-days, 'day')} ago`
                : days === 0
                  ? 'Today'
                  : `In ${countOf(days, 'day')}`}
            </Chip>
          </span>
        );
      },
    },
    {
      key: 'trace',
      header: 'History',
      render: (b) => (
        <span onClick={(e) => e.stopPropagation()} role="presentation">
          <TextLink
            to={`${erpModulePath('inventory', 'batch-trace')}?id=${encodeURIComponent(String(b.id))}`}
          >
            Trace
          </TextLink>
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={CalendarClockIcon}
      eyebrow="Inventory"
      title="Expiry"
      description="Batches by expiry date: sell, move or write off what expires first."
      actions={
        <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
      }
    >
      <ErpStack>
        {!data.data && !data.error ? (
          <KpiStripSkeleton />
        ) : data.data ? (
          <KpiRow label="Expiry" busy={data.loading}>
            <StatTile
              label="Expired"
              value={formatQuantity(totals.expired.quantity)}
              hint={`${countOf(totals.expired.batches, 'batch', 'batches')} still in stock`}
              tone={totals.expired.batches > 0 ? 'bad' : 'good'}
            />
            <StatTile
              label="Within 7 days"
              value={formatQuantity(totals.week.quantity)}
              hint={countOf(totals.week.batches, 'batch', 'batches')}
              tone={totals.week.batches > 0 ? 'bad' : 'neutral'}
            />
            <StatTile
              label="Within 30 days"
              value={formatQuantity(totals.month.quantity)}
              hint={countOf(totals.month.batches, 'batch', 'batches')}
              tone={totals.month.batches > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="No expiry date"
              value={formatCount(totals.none.batches)}
              hint="Batches to date"
              to={erpModulePath('inventory', 'batches')}
            />
          </KpiRow>
        ) : null}

        {data.error && data.data && (
          <InlineLoadFailed quiet what="batches" error={data.error} onRetry={data.reload} />
        )}
        {data.error && !data.data ? (
          <LoadFailed title="Could not load batches" error={data.error} onRetry={data.reload} />
        ) : (
          <>
            <ErpSection
              title="Units expiring, week by week"
              description="The next 12 weeks; expired batches are counted above"
              padded
            >
              {!data.data ? (
                <Skeleton className="h-36" />
              ) : (
                <ol
                  className="flex h-36 items-end gap-1.5"
                  aria-label="Units expiring in each of the next 12 weeks"
                >
                  {weeks.map((w, i) => (
                    <li
                      key={w.start}
                      className="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1"
                    >
                      <span className="sr-only">{`${dayRangeLabel(w.start, addDays(w.start, 6))}: ${formatQuantity(w.quantity)} ${plural(w.quantity, 'unit')} in ${countOf(w.batches, 'batch', 'batches')}`}</span>
                      <span
                        aria-hidden="true"
                        className={cn(chromeText.tight, 'text-ink3 tabular-nums')}
                      >
                        {w.quantity > 0 ? formatQuantity(w.quantity) : ''}
                      </span>
                      <span
                        aria-hidden="true"
                        className={cn(
                          'w-full max-w-8 rounded-t-sm',
                          i === 0 ? 'bg-bad' : i < 5 ? 'bg-warn' : 'bg-[var(--eh,var(--accent))]',
                        )}
                        style={{
                          height: `${Math.max(2, (w.quantity / peak) * 100)}%`,
                          opacity: w.quantity > 0 ? 0.9 : 0.2,
                        }}
                      />
                      <span aria-hidden="true" className={cn(chromeText.tight, 'text-ink3')}>
                        {i === 0 ? 'This wk' : dayShortLabel(w.start)}
                      </span>
                    </li>
                  ))}
                </ol>
              )}
            </ErpSection>

            <ErpToolbar
              label="Batch filters"
              sticky
              print="params"
              start={
                <Segments
                  label="Expiry window"
                  options={FILTERS.map((f) => ({
                    ...f,
                    ...(f.value && f.value !== 'soon' && data.data
                      ? { count: totals[f.value as ExpiryWindow].batches }
                      : {}),
                  }))}
                  value={filter}
                  onChange={setWindow}
                />
              }
              end={
                data.data ? (
                  <span className="flex flex-wrap items-center gap-2">
                    {warehouses.length > 1 && (
                      <select
                        aria-label="Warehouse"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={warehouseId}
                        onChange={(e) => setWarehouseId(e.target.value || null, { push: true })}
                      >
                        <option value="">All warehouses</option>
                        {warehouses.map(([id, name]) => (
                          <option key={id} value={id}>
                            {name}
                          </option>
                        ))}
                      </select>
                    )}
                    <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                      {showingOf(shownRows.length, rows.length, 'batch', 'batches')}
                    </span>
                  </span>
                ) : undefined
              }
            />
            <DataTable
              label="Batches"
              columns={columns}
              rows={shownRows}
              rowKey={(b) => String(b.id)}
              loading={data.loading && !data.data}
              failed={data.error !== null}
              sort={sort}
              onSort={setSort}
              onRowActivate={openBatch}
              activeKey={activeKey}
              empty={{
                icon: <PackageCheckIcon />,
                title:
                  filter === 'soon'
                    ? 'Nothing expires in the next 30 days'
                    : filter !== ''
                      ? 'No batch in this window'
                      : warehouseId
                        ? 'No batch in this warehouse'
                        : 'No batch holds stock yet',
                hint: 'Batches are recorded when goods are received with a batch number.',
                ...(filter !== '' || warehouseId
                  ? {
                      action: (
                        <Btn variant="quiet" onClick={showAll}>
                          Show all batches
                        </Btn>
                      ),
                    }
                  : {}),
              }}
            />
            {data.data && !data.data.complete && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {`The newest ${countOf(data.data.items.length, 'active batch', 'active batches')} are counted.`}
              </p>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
