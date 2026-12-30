import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { BoxesIcon, PackageCheckIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, daysBetween } from '@erp/kit/days';
import { countOf, formatCount, formatDateTime, formatQuantity } from '@erp/kit/format';
import { dailyFlow, movementType, num, str, topMovers, type FlowDay } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { StockFlowChart } from '@erp/components/StockFlowChart';
import { TextLink } from '../components/links';
import { movementDateFilter, movementWindow } from '../lib/stockInsights';
import {
  isOutOfStock,
  lowStockKey,
  lowStockName,
  shortBy,
  type LowStockResponse,
} from '../lib/lowStock';

export const DASHBOARD_RANGES = [
  { value: '7', label: '7 days' },
  { value: '14', label: '14 days' },
  { value: '30', label: '30 days' },
] as const;
export type DashboardRange = (typeof DASHBOARD_RANGES)[number]['value'];

const MOVEMENT_SAMPLE = 200;
const MOVEMENT_FIELDS = [
  'id',
  'product_id',
  'product_name',
  'warehouse_id',
  'movement_type',
  'quantity',
  'warehouse_name',
  'reference_number',
  'moved_at',
  'created_at',
];

/** A list row's padding, following the screen density. */
const ROW = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]';
const PANEL_PAD = 'p-[var(--erp-panel-pad,0.75rem)]';

export function useMovementPreview(range: DashboardRange, warehouseId: string, enabled: boolean) {
  const { from, today } = movementWindow(range);
  const movements = useReviewResource(
    enabled ? `entity:StockMovement:dashboard:${from}:${today}:${warehouseId}` : null,
    (signal) =>
      listEntities('StockMovement', {
        size: MOVEMENT_SAMPLE,
        sort: '-moved_at',
        filter: {
          moved_at: movementDateFilter(from, today),
          ...(warehouseId ? { warehouse_id: warehouseId } : {}),
        },
        fields: MOVEMENT_FIELDS,
        signal,
      }),
  );
  const query = new URLSearchParams({ range });
  if (warehouseId) query.set('warehouse', warehouseId);
  const ledgerQuery = new URLSearchParams();
  if (warehouseId) ledgerQuery.set('f.warehouse_id', warehouseId);
  const ledgerPath = erpModulePath('inventory', 'movements');
  return {
    from,
    today,
    movements,
    flowLink: `${erpModulePath('inventory', 'flow')}?${query}`,
    ledgerLink: warehouseId ? `${ledgerPath}?${ledgerQuery}` : ledgerPath,
  };
}

export function FlowPanel({
  preview: { from, today, movements, flowLink, ledgerLink },
}: {
  readonly preview: ReturnType<typeof useMovementPreview>;
}) {
  const days = useMemo(() => daysBetween(from, today), [from, today]);
  const rows = useMemo(() => movements.data?.items ?? [], [movements.data]);
  const total = movements.data?.total ?? 0;
  const flow: FlowDay[] = useMemo(() => dailyFlow(rows, days), [rows, days]);
  const movers = useMemo(() => topMovers(rows, 5), [rows]);
  const recent = rows.slice(0, 6);
  const sampled = total > rows.length || movements.data?.hasMore;
  const peakOut = Math.max(1, ...movers.map((m) => m.out));
  const error = movements.lastError || movements.error;
  const failed = Boolean(error) && !movements.data;
  const loading = !movements.data && !movements.error;
  const rangeLabel = dayRangeLabel(from, today);
  const rangeNote = <span className={cn(chromeText.xs, 'text-ink3')}>{rangeLabel}</span>;

  if (failed) {
    return (
      <ErpSection title="Stock in and out" padded landmark actions={rangeNote} resetKeys={[from]}>
        <LoadFailed
          title="Could not load movements"
          error={error}
          onRetry={movements.reload}
          bare
        />
      </ErpSection>
    );
  }

  return (
    <>
      <ErpSection
        title="Stock in and out"
        padded
        landmark
        actions={
          <>
            {rangeNote}
            <TextLink to={flowLink}>Full stock flow</TextLink>
          </>
        }
        resetKeys={[from, flowLink]}
      >
        {error && (
          <LoadFailed
            title="Could not refresh movements"
            error={error}
            onRetry={movements.reload}
            bare
            quiet
          />
        )}
        {loading ? (
          <Skeleton className="h-48" ariaLabel="Loading movements" />
        ) : rows.length === 0 ? (
          <EmptyState
            icon={<BoxesIcon />}
            title="No stock moved in this period"
            hint="Receipts, sales, transfers and adjustments show here as they happen."
            action={
              <TextLink to={flowLink} size="sm">
                Stock flow
              </TextLink>
            }
          />
        ) : (
          <>
            <StockFlowChart days={flow} title={`Units in and out, ${rangeLabel}`} />
            {sampled && (
              <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
                {`Drawn from the latest ${formatCount(rows.length)} of ${countOf(total, 'movement')} in this period.`}
              </p>
            )}
          </>
        )}
      </ErpSection>

      <ErpSection
        title="Most moved"
        description={
          sampled
            ? `Ranked by units out in the latest ${formatCount(rows.length)} movements`
            : 'Ranked by units out'
        }
        padded
        resetKeys={[from, flowLink]}
      >
        {loading ? (
          <Skeleton className="h-40" />
        ) : movers.length === 0 ? (
          <EmptyState title="Nothing moved yet" hint="Busy items rank here by units out." />
        ) : (
          <BreakdownList
            label="Items by units moved out"
            tone="warn"
            rows={movers.map((m) => ({
              key: m.productId,
              name: m.name,
              value: `${formatQuantity(m.out)} out`,
              detail: `${formatQuantity(m.in)} in · ${countOf(m.moves, 'move')}`,
              share: m.out / peakOut,
            }))}
          />
        )}
      </ErpSection>

      <ErpSection
        title="Latest movements"
        count={movements.data ? recent.length : undefined}
        resetKeys={[from, flowLink]}
        actions={<TextLink to={ledgerLink}>Stock ledger</TextLink>}
      >
        {loading ? (
          <div className={PANEL_PAD}>
            <Skeleton className="h-32" />
          </div>
        ) : recent.length === 0 ? (
          <EmptyState
            title="No movements yet"
            action={
              <TextLink to={ledgerLink} size="sm">
                Stock ledger
              </TextLink>
            }
          />
        ) : (
          <ul className="divide-y divide-edge" aria-label="Latest stock movements">
            {recent.map((m) => {
              const type = movementType(m['movement_type']);
              const quantity = num(m['quantity']);
              const params = new URLSearchParams({ record: String(m.id) });
              const product = str(m['product_id']);
              const warehouse = str(m['warehouse_id']);
              if (product) params.set('f.product_id', product);
              if (warehouse) params.set('f.warehouse_id', warehouse);
              return (
                <li key={String(m.id)}>
                  <Link
                    to={`${erpModulePath('inventory', 'movements')}?${params}`}
                    className={cn(ROW, focusRing, 'flex items-center gap-2 hover:bg-panel2')}
                  >
                    <span
                      aria-hidden="true"
                      data-tone={type.tone}
                      className="erp-dot size-2 shrink-0 rounded-full"
                    />
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                        {str(m['product_name']) || 'Unnamed item'}
                      </span>
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        {[type.label, str(m['warehouse_name']), str(m['reference_number'])]
                          .filter(Boolean)
                          .join(' · ')}
                        {formatDateTime(m['moved_at'] ?? m['created_at']) && (
                          <>
                            {' · '}
                            <Timestamp value={m['moved_at'] ?? m['created_at']} show="relative" />
                          </>
                        )}
                      </span>
                    </span>
                    <span
                      className={cn(
                        chromeText.sm,
                        'erp-num shrink-0 font-medium',
                        quantity >= 0 ? 'text-good' : 'text-warn',
                      )}
                    >
                      {quantity >= 0 ? '+' : '−'}
                      {formatQuantity(Math.abs(quantity))}
                    </span>
                  </Link>
                </li>
              );
            })}
          </ul>
        )}
      </ErpSection>
    </>
  );
}

/** The items most below their reorder level, each with how far it has to go. */
export function useLowStockPreview() {
  return useReviewResource('entity:StockLevel:low-stock:dashboard', (signal) =>
    callErpFunction<LowStockResponse>('getLowStockItems', { limit: 6, by_product: true }, signal),
  );
}

export function LowStockPanel({
  low,
  canOpenProduct,
}: {
  readonly low: ReturnType<typeof useLowStockPreview>;
  readonly canOpenProduct: boolean;
}) {
  const items = low.data?.items ?? [];
  const error = low.lastError || low.error;
  const productPath = (id: string) => erpModulePath('catalog', `products/${id}`);
  return (
    <ErpSection
      title="Running low"
      description="Reorder alerts across all warehouses"
      count={low.data?.count}
      landmark
      actions={
        <TextLink to={erpModulePath('inventory', 'low-stock')}>
          {low.data?.count ? `All ${formatCount(low.data.count)}` : 'Low stock'}
        </TextLink>
      }
    >
      {error && low.data && (
        <LoadFailed
          title="Could not refresh low stock"
          error={error}
          onRetry={low.reload}
          bare
          quiet
        />
      )}
      {error && !low.data ? (
        <LoadFailed title="Could not load low stock" error={error} onRetry={low.reload} bare />
      ) : !low.data ? (
        <div className={PANEL_PAD}>
          <Skeleton className="h-40" />
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          icon={<PackageCheckIcon />}
          title="Nothing is running low"
          hint="Every tracked item is above its reorder level."
        />
      ) : (
        <ul className="divide-y divide-edge" aria-label="Items at or below their reorder level">
          {items.map((item) => {
            const name = lowStockName(item);
            const tone = isOutOfStock(item) ? 'bad' : 'warn';
            const body = (
              <>
                <span className="flex min-w-0 items-baseline gap-2">
                  <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                    {name}
                  </span>
                  <Chip tone={tone} icon={null} mono>
                    {isOutOfStock(item) ? 'Out' : formatQuantity(item.on_hand)}
                  </Chip>
                </span>
                <Meter
                  value={Math.max(0, item.on_hand)}
                  max={Math.max(1, item.threshold)}
                  tone={tone}
                  height={4}
                  label={`${name}: ${formatQuantity(item.on_hand)} of a reorder level of ${formatQuantity(item.threshold)}`}
                />
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {item.warehouse_name ||
                    (item.warehouse_id ? 'Selected warehouse' : 'All warehouses')}
                  {shortBy(item) > 0 && ` · Short by ${formatQuantity(shortBy(item))}`}
                  {item.suggested_quantity != null &&
                    ` · Suggested order ${formatQuantity(item.suggested_quantity)}`}
                </span>
              </>
            );
            return (
              <li key={lowStockKey(item)}>
                {canOpenProduct ? (
                  <Link
                    to={productPath(encodeURIComponent(item.product_id))}
                    className={cn(focusRing, ROW, 'flex flex-col gap-1.5 hover:bg-panel2')}
                  >
                    {body}
                  </Link>
                ) : (
                  <div className={cn(ROW, 'flex flex-col gap-1.5')}>{body}</div>
                )}
                {item.warehouse_id && (
                  <TextLink
                    size="sm"
                    to={`${erpModulePath('inventory', 'low-stock')}?warehouse=${encodeURIComponent(item.warehouse_id)}`}
                  >
                    View warehouse shortages
                  </TextLink>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}
