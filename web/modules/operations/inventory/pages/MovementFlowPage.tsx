import { useMemo, useState } from 'react';
import { ActivityIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayAxisLabel, dayLongLabel, dayRangeLabel, daysBetween } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { hueForName } from '@linearbits/sdk';
import { countOf, formatCount, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { dailyFlow, movementType, num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StockFlowChart } from '@erp/components/StockFlowChart';
import { TextLink } from '../components/links';
import {
  flowByType,
  movementDateFilter,
  movementWindow,
  typeTotals,
  type TypeDay,
} from '../lib/stockInsights';

const RANGES = [
  { value: '7', label: '7 days' },
  { value: '14', label: '14 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
] as const;
type Range = (typeof RANGES)[number]['value'];
const RANGE_VALUES: readonly Range[] = RANGES.map((r) => r.value);

async function loadMovements(
  from: string,
  to: string,
  productId: string,
  warehouseId: string,
  signal: AbortSignal,
) {
  return collectPages(
    (page, size) =>
      listEntities('StockMovement', {
        page,
        size,
        sort: '-moved_at',
        filter: {
          moved_at: movementDateFilter(from, to),
          ...(productId ? { product_id: productId } : {}),
          ...(warehouseId ? { warehouse_id: warehouseId } : {}),
        },
        fields: [
          'id',
          'product_id',
          'product_name',
          'movement_type',
          'quantity',
          'moved_at',
          'created_at',
        ],
        signal,
      }),
    { maxPages: 10 },
  );
}

/** Units per day stacked by movement type; a hidden table carries the values. */
function TypeChart({
  days,
  types,
}: {
  readonly days: readonly TypeDay[];
  readonly types: readonly string[];
}) {
  const [active, setActive] = useState<number | null>(null);
  const peak = Math.max(1, ...days.map((d) => d.total));
  const labelEvery = Math.max(1, Math.ceil(days.length / 8));
  const shown = active === null ? undefined : days[active];
  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2">
      <figcaption className={cn(chromeText.xs, 'flex flex-wrap items-center gap-3 text-ink3')}>
        {types.map((t) => (
          <span key={t} className="inline-flex items-center gap-1" data-erp-hue={hueForName(t)}>
            <span aria-hidden="true" className="size-2 rounded-sm bg-[var(--eh)]" />
            {movementType(t).label}
          </span>
        ))}
        <span className="erp-num ms-auto min-h-4 text-ink2" aria-hidden="true">
          {shown
            ? `${dayLongLabel(shown.day)} · ${formatQuantity(shown.total)} ${plural(shown.total, 'unit')}`
            : ''}
        </span>
      </figcaption>
      <div
        aria-hidden="true"
        className="flex h-44 items-end gap-[2px]"
        onPointerLeave={() => setActive(null)}
      >
        {days.map((d, i) => (
          <div
            key={d.day}
            className={cn(
              'flex h-full min-w-0 flex-1 flex-col justify-end rounded-sm',
              active === i && 'bg-[var(--eh-soft,var(--surface-2))]',
            )}
            onPointerEnter={() => setActive(i)}
            onPointerDown={() => setActive(i)}
          >
            {types.map((t) =>
              d.byType[t] ? (
                <span
                  key={t}
                  data-erp-hue={hueForName(t)}
                  className="mx-auto block w-full max-w-5 bg-[var(--eh)] first:rounded-t-sm"
                  style={{ height: `${((d.byType[t] ?? 0) / peak) * 100}%` }}
                />
              ) : null,
            )}
          </div>
        ))}
      </div>
      <div aria-hidden="true" className="flex gap-[2px]">
        {days.map((d, i) => (
          <span
            key={d.day}
            className={cn(chromeText.tight, 'min-w-0 flex-1 truncate text-center text-ink3')}
          >
            {i % labelEvery === 0 ? dayAxisLabel(d.day, days.length) : ''}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>Units moved per day by movement type</caption>
        <thead>
          <tr>
            <th scope="col">Day</th>
            {types.map((t) => (
              <th key={t} scope="col">
                {movementType(t).label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {days.map((d) => (
            <tr key={d.day}>
              <th scope="row">{dayLongLabel(d.day)}</th>
              {types.map((t) => (
                <td key={t}>{formatQuantity(d.byType[t] ?? 0)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}

/**
 * `/erp/inventory/flow`: stock movements day by day (linear-erp
 * `StockMovementsContent` chart): units moved stacked by type, units in and
 * out, and the totals per type, for the whole company or one product
 * (`?product=`), over 7, 14, 30 or 90 days (`?range=`), optionally one type (`?type=`).
 */
export default function MovementFlowPage() {
  const [range, setRange] = useQueryParam<Range>('range', '30', { allowed: RANGE_VALUES });
  const [productId, setProductId] = useQueryParam('product', '');
  const [warehouseId, setWarehouseId] = useQueryParam('warehouse', '');
  const [type, setType] = useQueryParam('type', '');
  const [direction, setDirection] = useQueryParam('direction', '');
  const can = useErpCan();
  const { from, today } = movementWindow(range);
  const days = useMemo(() => daysBetween(from, today), [from, today]);

  const data = useReviewResource(
    `entity:StockMovement:inventory-flow:${from}:${today}:${productId}:${warehouseId}`,
    (signal) => loadMovements(from, today, productId, warehouseId, signal),
  );
  const all = useMemo(() => data.data?.items ?? [], [data.data]);
  const directed = useMemo(() => {
    if (direction === 'in') return all.filter((m) => num(m['quantity']) > 0);
    if (direction === 'out') return all.filter((m) => num(m['quantity']) < 0);
    return all;
  }, [all, direction]);
  const totals = useMemo(() => typeTotals(directed), [directed]);
  const rows = useMemo(
    () => (type ? directed.filter((m) => (str(m['movement_type']) || 'other') === type) : directed),
    [directed, type],
  );
  const byType = useMemo(() => flowByType(rows, days), [rows, days]);
  const inOut = useMemo(() => dailyFlow(rows, days), [rows, days]);
  const shownTypes = useMemo(
    () => (type ? totals.filter((t) => t.type === type) : totals).map((t) => t.type),
    [totals, type],
  );
  const unitsIn = inOut.reduce((s, d) => s + d.in, 0);
  const unitsOut = inOut.reduce((s, d) => s + d.out, 0);
  const busiest = byType.reduce<TypeDay | null>(
    (best, d) => (!best || d.total > best.total ? d : best),
    null,
  );
  const peakUnits = Math.max(1, ...totals.map((t) => t.units));
  const sampled = data.data?.truncated || (data.data?.total ?? 0) > all.length;
  const error = data.lastError ?? data.error;
  const ledgerFilters = new URLSearchParams();
  if (productId) ledgerFilters.set('f.product_id', productId);
  if (warehouseId) ledgerFilters.set('f.warehouse_id', warehouseId);
  if (type && type !== 'other') ledgerFilters.set('f.movement_type', type);
  const ledger = `${erpModulePath('inventory', 'movements')}${ledgerFilters.size ? `?${ledgerFilters}` : ''}`;

  return (
    <ErpPage
      size="default"
      icon={ActivityIcon}
      eyebrow="Inventory"
      title="Stock flow"
      description="How stock moved day by day: receipts, sales, transfers, returns and adjustments."
      actions={
        <>
          {can('inventory_reports:export') && (
            <ReportCsvButton
              title={`Stock flow ${from} ${today}`}
              header={['Date', 'Movements', 'Units in', 'Units out', 'Net change']}
              disabled={!rows.length || sampled || data.loading || Boolean(error)}
              rows={() =>
                inOut.map((day) => [
                  day.day,
                  day.count,
                  day.in.toFixed(4),
                  day.out.toFixed(4),
                  (day.in - day.out).toFixed(4),
                ])
              }
            />
          )}
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Stock flow filters"
          align="end"
          print="params"
          start={
            <>
              <Segments
                label="Period"
                options={RANGES}
                value={range}
                onChange={(next) => setRange(next)}
              />
              <select
                className={cn(INPUT_CLS, 'w-auto')}
                aria-label="Movement direction"
                value={direction}
                onChange={(event) => setDirection(event.target.value)}
              >
                <option value="">Both directions</option>
                <option value="in">Incoming</option>
                <option value="out">Outgoing</option>
              </select>
              {can('warehouse:view') ? (
                <div className="flex w-56 max-w-full flex-col gap-0.5">
                  <span aria-hidden="true" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                    Warehouse
                  </span>
                  <RefPicker
                    entity="Warehouse"
                    name="warehouse"
                    label="Warehouse"
                    value={warehouseId}
                    onChange={(id) => setWarehouseId(id, { push: true })}
                    placeholder="All warehouses"
                  />
                </div>
              ) : warehouseId ? (
                <Btn variant="quiet" size="xs" onClick={() => setWarehouseId('', { push: true })}>
                  All warehouses
                </Btn>
              ) : null}
              <div className="flex w-56 max-w-full flex-col gap-0.5">
                <span aria-hidden="true" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                  Product
                </span>
                <RefPicker
                  entity="Product"
                  name="product"
                  label="Product"
                  value={productId}
                  onChange={(id) => setProductId(id)}
                  placeholder="Every product"
                />
              </div>
              {productId && (
                <Btn
                  variant="quiet"
                  size="xs"
                  icon={<XIcon className="size-3.5" />}
                  onClick={() => setProductId('')}
                >
                  Every product
                </Btn>
              )}
            </>
          }
          end={
            <TextLink to={ledger} className="print:hidden">
              Stock ledger
            </TextLink>
          }
        />

        {!data.data && !data.error ? (
          <KpiStripSkeleton />
        ) : data.data ? (
          <KpiRow label="Flow" busy={data.loading}>
            <StatTile
              label="Movements"
              value={formatCount(rows.length)}
              hint={dayRangeLabel(from, today)}
              spark={byType.map((d) => d.total)}
            />
            <StatTile
              label="Units in"
              value={formatQuantity(unitsIn)}
              tone="good"
              spark={inOut.map((d) => d.in)}
            />
            <StatTile
              label="Units out"
              value={formatQuantity(unitsOut)}
              tone="warn"
              spark={inOut.map((d) => d.out)}
            />
            <StatTile
              label="Net change"
              value={formatQuantity(unitsIn - unitsOut)}
              spark={inOut.map((day) => day.in - day.out)}
            />
            <StatTile
              label="Busiest day"
              value={busiest && busiest.total > 0 ? dayAxisLabel(busiest.day, 30) : '—'}
              hint={
                busiest && busiest.total > 0
                  ? `${formatQuantity(busiest.total)} ${plural(busiest.total, 'unit')} moved`
                  : 'No movement'
              }
            />
          </KpiRow>
        ) : null}
        {sampled && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {`The latest ${formatCount(all.length)} of ${countOf(data.data?.total ?? 0, 'movement')} are drawn; pick a product or a shorter period for all of them.`}
          </p>
        )}

        {error && data.data && (
          <InlineLoadFailed quiet what="movements" error={error} onRetry={data.reload} />
        )}
        {error && !data.data ? (
          <LoadFailed title="Could not load movements" error={error} onRetry={data.reload} />
        ) : (
          <>
            <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
              <ErpSection
                title="Units moved, by type"
                padded
                landmark
                resetKeys={[range, productId, type]}
              >
                <ErpStack tight>
                  {(totals.length > 1 || type) && (
                    <Segments
                      label="Movement type"
                      options={[
                        { value: '', label: 'All', count: directed.length },
                        ...totals.map((t) => ({
                          value: t.type,
                          label: movementType(t.type).label,
                          count: t.count,
                        })),
                      ]}
                      value={type}
                      onChange={(next) => setType(next)}
                    />
                  )}
                  {!data.data ? (
                    <Skeleton className="h-44" />
                  ) : rows.length === 0 ? (
                    <EmptyState
                      icon={<ActivityIcon />}
                      title={all.length ? 'No matching movements' : 'No stock moved in this period'}
                      hint={
                        all.length
                          ? 'Change the direction or movement type.'
                          : 'Pick a longer period, or every product.'
                      }
                      action={
                        range !== '90' || productId || direction || type ? (
                          <span className="flex flex-wrap justify-center gap-2">
                            {direction && (
                              <Btn variant="quiet" onClick={() => setDirection('')}>
                                Both directions
                              </Btn>
                            )}
                            {range !== '90' && (
                              <Btn variant="quiet" onClick={() => setRange('90')}>
                                Show 90 days
                              </Btn>
                            )}
                            {productId && (
                              <Btn variant="quiet" onClick={() => setProductId('')}>
                                Show every product
                              </Btn>
                            )}
                          </span>
                        ) : undefined
                      }
                    />
                  ) : (
                    <TypeChart days={byType} types={shownTypes} />
                  )}
                </ErpStack>
              </ErpSection>
              <ErpSection
                title="By type"
                count={totals.length || undefined}
                padded
                resetKeys={[range, productId]}
              >
                {!data.data ? (
                  <Skeleton className="h-40" />
                ) : totals.length === 0 ? (
                  <EmptyState title="No movement in this period" />
                ) : (
                  <BreakdownList
                    label="Units moved per movement type"
                    rows={totals.map((t) => ({
                      key: t.type,
                      name: movementType(t.type).label,
                      value: `${formatQuantity(t.units)} ${plural(t.units, 'unit')}`,
                      detail: countOf(t.count, 'movement'),
                      share: t.units / peakUnits,
                    }))}
                  />
                )}
              </ErpSection>
            </ErpColumns>
            <ErpSection title="In and out" padded landmark resetKeys={[range, productId, type]}>
              {!data.data ? (
                <Skeleton className="h-44" />
              ) : (
                <StockFlowChart
                  days={inOut}
                  title={`Units in and out over the last ${range} days`}
                />
              )}
            </ErpSection>
            {rows.length > 0 && (
              <ErpSection title="Daily movements" landmark defaultCollapsed>
                <div className="overflow-x-auto">
                  <table
                    className={cn(chromeText.sm, 'w-full text-end')}
                    aria-label="Daily movements"
                  >
                    <thead>
                      <tr className="border-b border-edge text-ink3">
                        <th scope="col" className="p-2 text-start">
                          Date
                        </th>
                        <th scope="col">Movements</th>
                        <th scope="col">In</th>
                        <th scope="col">Out</th>
                        <th scope="col" className="pe-2">
                          Net change
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {inOut
                        .filter((day) => day.count > 0)
                        .reverse()
                        .map((day) => (
                          <tr key={day.day} className="border-b border-edge erp-num">
                            <th scope="row" className="p-2 text-start font-normal">
                              {dayLongLabel(day.day)}
                            </th>
                            <td>{formatCount(day.count)}</td>
                            <td>{formatQuantity(day.in)}</td>
                            <td>{formatQuantity(day.out)}</td>
                            <td className="pe-2">{formatQuantity(day.in - day.out)}</td>
                          </tr>
                        ))}
                    </tbody>
                  </table>
                </div>
              </ErpSection>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
