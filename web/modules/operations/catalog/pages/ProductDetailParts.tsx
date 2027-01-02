import { useMemo, type ReactNode } from 'react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { addDays, daysBetween, localDayStart, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { formatCount, formatDate, formatDateTime } from '@erp/kit/format';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { readLowStock } from '../lib/lowStock';

const VARIANT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'attributes',
  'pricing_mode',
  'price',
  'price_extra',
  'cost_price',
  'is_active',
  'reorder_level',
];
const LEVEL_FIELDS = [
  'id',
  'product_variant_id',
  'warehouse_id',
  'quantity_on_hand',
  'quantity_reserved',
  'quantity_available',
  'bin_location',
];
const MOVEMENT_FIELDS = [
  'id',
  'movement_type',
  'quantity',
  'warehouse_name',
  'reference_number',
  'moved_at',
  'created_at',
  'unit_cost',
  'product_variant_id',
];

/** "Nov 18, 2026": a plain day as it is, a timestamp on the viewer's own calendar day. */
export const dayOf = (value: string) => formatDate(value) || '—';

/** A capped list's note: "The latest 8 are shown". */
export const latestShown = (shown: number) =>
  shown === 1 ? 'Only the latest is shown' : `The latest ${formatCount(shown)} are shown`;

export function DetailRow({
  label,
  children,
}: {
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3 py-1.5">
      <dt className={cn(chromeText.xs, 'shrink-0 text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 truncate text-end text-ink')}>{children}</dd>
    </div>
  );
}

/** A panel's read that failed: the bare failure card ("Could not load <what>.") with a retry. */
export function PanelError({
  what,
  error,
  onRetry,
}: {
  readonly what: string;
  readonly error: string;
  readonly onRetry: () => void;
}) {
  return <LoadFailed bare title={`Could not load ${what}.`} error={error} onRetry={onRetry} />;
}

export function PanelSkeleton({ className = 'h-24' }: { readonly className?: string }) {
  return (
    <div className="p-[var(--erp-panel-pad,0.75rem)]">
      <Skeleton className={className} />
    </div>
  );
}

export interface TimelineEntry {
  readonly id: string;
  readonly title: ReactNode;
  readonly meta: ReactNode;
  readonly action?: ReactNode;
}

/** "5 min. ago · Ana · Price fix": when it happened (full date as its tooltip), then who and why. */
export function EntryMeta({
  at,
  show,
  details,
}: {
  readonly at: string;
  readonly show: 'relative' | 'datetime';
  readonly details: readonly string[];
}) {
  const text = details.filter(Boolean).join(' · ');
  const dated = formatDateTime(at) !== '';
  return (
    <>
      <Timestamp value={at} show={show} />
      {text && (dated ? ` · ${text}` : text)}
    </>
  );
}

/** A dotted vertical timeline, newest first (edits, price changes). */
export function Timeline({
  label,
  entries,
  titleClassName,
}: {
  readonly label: string;
  readonly entries: readonly TimelineEntry[];
  readonly titleClassName?: string | undefined;
}) {
  return (
    <ol className="flex flex-col px-3 py-2" aria-label={label}>
      {entries.map((entry) => (
        <li key={entry.id} className="relative border-s border-edge ps-3 pb-2.5 last:pb-0">
          <span
            aria-hidden="true"
            className="absolute top-1.5 -start-[3.5px] size-1.5 rounded-full bg-[var(--eh,var(--accent))]"
          />
          <p className={cn(chromeText.sm, 'text-ink', titleClassName)}>{entry.title}</p>
          <p className={cn(chromeText.xs, 'text-ink3')}>{entry.meta}</p>
          {entry.action}
        </li>
      ))}
    </ol>
  );
}

/** Every stock level of one product (each variant and warehouse), however many pages. */
export function readProductLevels(id: string, signal: AbortSignal) {
  return collectPages(
    (page, size) =>
      listEntities('StockLevel', {
        page,
        size,
        sort: 'id',
        filter: { product_id: id },
        fields: LEVEL_FIELDS,
        signal,
      }),
    { maxPages: Infinity },
  );
}

/** Every variant of one product, by name, however many pages. */
export function readProductVariants(id: string, signal: AbortSignal) {
  return collectPages(
    (page, size) =>
      listEntities('ProductVariant', {
        page,
        size,
        sort: 'name',
        filter: { product_id: id },
        fields: VARIANT_FIELDS,
        signal,
      }),
    { maxPages: Infinity },
  );
}

export function useProductLevels(id: string, enabled: boolean) {
  return useErpResource(enabled ? `entity:StockLevel:product:${id}` : null, (signal) =>
    readProductLevels(id, signal),
  );
}

/** What of the product is on the low stock list; undefined until that is known. */
export function useProductLowStock(id: string, enabled: boolean) {
  return useErpResource(enabled ? `entity:StockLevel:low-stock:product:${id}` : null, (signal) =>
    readLowStock(id, signal),
  ).data;
}

export function useProductVariants(id: string) {
  return useErpResource(`entity:ProductVariant:of:${id}:detail`, (signal) =>
    readProductVariants(id, signal),
  );
}

export function useWarehouseNames(ids: readonly string[]) {
  const sorted = [...ids].sort();
  return useErpResource(
    sorted.length ? `entity:Warehouse:labels:${sorted.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Warehouse', sorted, signal, labelFields('Warehouse'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );
}

/**
 * The product's movements over the last `range` days (newest first, up to
 * 200) and those days, oldest first, for the flow chart.
 */
export function useProductMovements(productId: string, range: number) {
  const today = localIsoDay();
  const from = addDays(today, 1 - range);
  const days = useMemo(() => daysBetween(from, today), [from, today]);
  const movements = useErpResource(`entity:StockMovement:product:${productId}:${range}`, (signal) =>
    listEntities('StockMovement', {
      size: 200,
      sort: '-moved_at',
      filter: { product_id: productId, created_at: { $gte: localDayStart(from) } },
      fields: MOVEMENT_FIELDS,
      signal,
    }),
  );
  return { movements, days };
}
