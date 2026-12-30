import { Link } from 'react-router-dom';
import { BoxesIcon, HistoryIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatDateTime, formatQuantity } from '@erp/kit/format';
import { movementType, str } from '@erp/kit/supplyStock';
import { useReviewResource } from '@erp/components/useReviewResource';
import { CopyButton } from '@erp/components/CopyButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { TextLink } from '../components/links';
import {
  batchTraceCsv,
  batchProducts,
  loadBatchTrace,
  unitsPerPlace,
  type TracedMovement,
} from '../lib/batchReads';
import { daysUntil } from '../lib/stockInsights';
import { useTraceMovementFilters } from './TraceMovementFilters';

const STATUS: Record<string, { label: string; tone: 'good' | 'default' | 'bad' }> = {
  active: { label: 'In stock', tone: 'good' },
  depleted: { label: 'Used up', tone: 'default' },
  on_hold: { label: 'On hold', tone: 'bad' },
};
const SHOW = [
  { value: '', label: 'Everything' },
  { value: 'customers', label: 'Customers' },
  { value: 'sent', label: 'Sent to customers' },
] as const;
const linkCls = cn(focusRing, 'text-[var(--eh-ink,var(--accent))] hover:underline');

const columns: DataTableColumn<TracedMovement>[] = [
  { key: 'moved_at', header: 'Date', render: (m) => <Timestamp value={m.moved_at} /> },
  {
    key: 'type',
    header: 'Movement',
    render: (m) => {
      const type = movementType(m.movement_type);
      return (
        <span className="inline-flex items-center gap-1.5">
          <span
            aria-hidden="true"
            data-tone={type.tone}
            className="erp-dot size-1.5 rounded-full"
          />
          {type.label}
        </span>
      );
    },
  },
  {
    key: 'quantity',
    header: 'Quantity',
    align: 'right',
    render: (m) => (
      <span className={cn('erp-num', m.quantity >= 0 ? 'text-good' : 'text-warn')}>
        {`${m.quantity >= 0 ? '+' : '−'}${formatQuantity(Math.abs(m.quantity))}`}
      </span>
    ),
  },
  { key: 'warehouse', header: 'Warehouse', render: (m) => m.warehouse_name || '—' },
  {
    key: 'document',
    header: 'Document',
    render: (m) =>
      m.href ? (
        <Link to={m.href} className={linkCls}>
          {m.reference_number || 'Open'}
        </Link>
      ) : (
        m.reference_number || '—'
      ),
  },
  { key: 'party', header: 'Supplier or customer', render: (m) => m.party || '—' },
];

/** One batch: what it is, where its units are, who sent it and who received it. */
export function BatchTraceView({ batchId }: { readonly batchId: string }) {
  const [show, setShow] = useQueryParam<string>('show', '', { allowed: ['', 'customers', 'sent'] });
  const can = useErpCan();
  const canSeeProducts = can('product:view');
  const read = useReviewResource(
    `entity:StockMovement:batch-trace:${batchId}:${canSeeProducts}`,
    async (signal) => {
      const loaded = await loadBatchTrace(batchId, signal);
      const product = loaded.trace.batch.product_id;
      const names = await batchProducts([product], signal, canSeeProducts);
      return { ...loaded, product: str(names.get(product)?.['name']) || product || 'Product' };
    },
  );
  const { rows, controls, filtered, clear } = useTraceMovementFilters(
    (read.data?.movements ?? []).filter(
      (m) =>
        !show ||
        (m.customer &&
          (show !== 'sent' ||
            (m.quantity < 0 && ['sale', 'invoice', 'sales_delivery'].includes(m.reference_type)))),
    ),
    (m) => ({
      kind: m.movement_type,
      warehouse: m.warehouse_name,
      reference: str(m.reference_number),
      party: m.party,
    }),
    'Document or party',
  );
  const error = read.lastError || read.error;
  if (error) {
    return <LoadFailed title="Could not trace the batch" error={error} onRetry={read.reload} />;
  }
  if (!read.data) return <Skeleton className="h-40" ariaLabel="Tracing the batch" />;

  const { trace, product, partiesMissing } = read.data;
  const { batch } = trace;
  const status = STATUS[batch.status] ?? { label: batch.status || 'Unknown', tone: 'default' };
  const days = daysUntil(batch.expiry_date, localIsoDay());
  const places = unitsPerPlace(trace.places);
  const csv = batchTraceCsv(rows, (type) => movementType(type).label);
  const link = new URL(erpModulePath('inventory', 'batch-trace'), window.location.origin);
  link.searchParams.set('id', batch.id);
  const sent = rows.reduce((sum, row) => sum - row.quantity, 0);

  return (
    <ErpStack>
      <section
        aria-label="Batch"
        className="erp-band flex flex-wrap items-center gap-3 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
      >
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-10">
          <BoxesIcon className="size-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.sm, 'font-mono font-semibold text-ink')}>
            {batch.batch_number}
          </p>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {canSeeProducts && batch.product_id ? (
              <Link
                to={erpModulePath('catalog', `products/${encodeURIComponent(batch.product_id)}`)}
                className={linkCls}
              >
                {product}
              </Link>
            ) : (
              product
            )}
            {batch.status === 'on_hold' && batch.hold_reason && ` · Held: ${batch.hold_reason}`}
          </p>
        </div>
        <span className="flex flex-wrap gap-1.5">
          <CopyButton label="Copy batch trace link" value={link.href} />
          <RefreshButton loading={read.loading} onClick={read.reload} updatedAt={read.updatedAt} />
          <Chip tone={status.tone} icon={null}>
            {status.label}
          </Chip>
          <Chip tone={days === null ? 'default' : days < 0 ? 'bad' : 'good'} icon={null}>
            {days === null
              ? 'No expiry date'
              : `${days < 0 ? 'Expired' : 'Expires'} ${dayMediumLabel(batch.expiry_date)}`}
          </Chip>
        </span>
      </section>

      <SplitView
        inspectorTitle="Where it is now"
        inspectorResetKeys={[batchId]}
        inspector={
          <>
            <dl className="m-0 divide-y divide-edge px-3 py-1">
              {[
                ...places.map((p) => [p.name, p.quantity, p.id || 'unrecorded'] as const),
                ...(trace.in_transit > 0
                  ? [['Between warehouses', trace.in_transit, 'in-transit'] as const]
                  : []),
                ['Total', batch.quantity, 'total'] as const,
              ].map(([label, quantity, key]) => (
                <div key={key} className="flex items-baseline justify-between gap-3 py-1.5">
                  <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                  <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>
                    {formatQuantity(quantity)}
                  </dd>
                </div>
              ))}
            </dl>
            {can('batch:edit') && (
              <p className="flex flex-wrap gap-3 border-t border-edge px-3 py-2">
                <TextLink
                  to={`${erpModulePath('inventory', 'batches')}?record=${encodeURIComponent(batchId)}`}
                >
                  Hold it or change its expiry date
                </TextLink>
              </p>
            )}
          </>
        }
      >
        <ErpSection
          title="History"
          landmark
          resetKeys={[batchId]}
          description="Stock movements visible to you, oldest first"
          count={rows.length || undefined}
          actions={
            <span className="flex flex-wrap items-center gap-2">
              <Segments
                label="Show"
                options={[...SHOW]}
                value={show}
                onChange={(value) => {
                  clear();
                  setShow(value);
                }}
              />
              <ReportCsvButton
                title={`Batch ${batch.batch_number}`}
                header={csv.header}
                rows={() => csv.rows}
                disabled={rows.length === 0 || read.loading}
              />
            </span>
          }
        >
          {(trace.unrecorded > 0 || trace.more || partiesMissing) && (
            <ul className={cn(chromeText.xs, 'm-0 list-none space-y-1 px-3 py-2 text-ink3')}>
              {trace.unrecorded > 0 && (
                <li>
                  {`${countOf(trace.unrecorded, 'unit')} in stock from before movements recorded their batch. How they came in is not listed.`}
                </li>
              )}
              {trace.more && (
                <li>{`Only the first ${countOf(trace.movements.length, 'movement')} are listed.`}</li>
              )}
              {partiesMissing && (
                <li>
                  Customer names could not be read; the documents may not be visible to your role.
                </li>
              )}
            </ul>
          )}
          {show === 'sent' && rows.length > 0 && (
            <p role="status" className={cn(chromeText.sm, 'm-0 px-3 py-2 text-ink2')}>
              {formatQuantity(sent)} units sent in {countOf(rows.length, 'shown movement')}. Returns
              and reversals are excluded.
            </p>
          )}
          {controls}
          <DataTable
            label="Movements of this batch"
            columns={columns}
            rows={rows}
            rowKey={(m) => m.movement_id}
            empty={{
              icon: <HistoryIcon />,
              title: filtered
                ? 'No matching movements'
                : show === 'sent'
                  ? 'No customer dispatches in the available history'
                  : show === 'customers'
                    ? 'No customer movements in the available history'
                    : 'No stock movement names this batch',
              hint: `Recorded ${formatDateTime(batch.created_at)}`,
            }}
          />
        </ErpSection>
      </SplitView>
    </ErpStack>
  );
}
