import { Link } from 'react-router-dom';
import { FingerprintIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatDateTime, formatQuantity } from '@erp/kit/format';
import { movementType, str } from '@erp/kit/supplyStock';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Timestamp } from '@erp/components/Timestamp';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { CELL, TextLink } from '../components/links';
import { listSerialMovements } from '../lib/serialTraceReads';
import { daysUntil, serialEvents, warrantyState } from '../lib/stockInsights';
import { useTraceMovementFilters } from './TraceMovementFilters';

const STATUS: Record<
  string,
  { label: string; tone: 'good' | 'warn' | 'accent' | 'default' | 'bad' }
> = {
  available: { label: 'Available', tone: 'good' },
  reserved: { label: 'Reserved', tone: 'warn' },
  sold: { label: 'Sold', tone: 'accent' },
  returned: { label: 'Returned', tone: 'default' },
  in_repair: { label: 'In repair', tone: 'warn' },
  retired: { label: 'Retired', tone: 'default' },
  in_transit: { label: 'In transit', tone: 'accent' },
  written_off: { label: 'Written off', tone: 'bad' },
};
const WARRANTY = {
  none: { label: 'No warranty recorded', tone: 'default' },
  active: { label: 'Under warranty', tone: 'good' },
  ending: { label: 'Warranty ending', tone: 'warn' },
  ended: { label: 'Warranty ended', tone: 'bad' },
} as const;
const dayOf = (value: unknown) => dayMediumLabel(str(value).slice(0, 10)) || '—';
const linkCls = cn(focusRing, 'text-[var(--eh-ink,var(--accent))] hover:underline');
const statusLabel = (value: unknown) => STATUS[str(value)]?.label ?? str(value);

async function labelOf(entity: string, id: string, signal: AbortSignal): Promise<string> {
  if (!id) return '';
  try {
    const [row] = await fetchEntitiesById(entity, [id], signal, labelFields(entity));
    return row ? pickRecordLabel(row) : '';
  } catch {
    return '';
  }
}

/** Units to choose from: a serial (or when it was received) and its status. */
export function SerialPickList({
  rows,
  primary,
  onPick,
  mono = false,
  label,
}: {
  readonly label: string;
  readonly rows: readonly ErpRecord[];
  readonly primary: (row: ErpRecord) => string;
  readonly onPick: (row: ErpRecord) => void;
  readonly mono?: boolean;
}) {
  return (
    <ul className="divide-y divide-edge" aria-label={label}>
      {rows.map((row) => (
        <li key={String(row.id)}>
          <button
            tabIndex={0}
            type="button"
            onClick={() => onPick(row)}
            className={cn(
              focusRing,
              chromeText.sm,
              CELL,
              'flex min-h-8 w-full items-center justify-between gap-2 text-start hover:bg-panel2',
            )}
          >
            <span className={cn('text-ink', mono && 'font-mono')}>{primary(row)}</span>
            <span className={cn(chromeText.xs, 'text-ink3')}>{statusLabel(row['status'])}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

/** One unit: what it is, where it is, its warranty, and every movement that carried it. */
export function Trace({ serial }: { readonly serial: ErpRecord }) {
  const can = useErpCan();
  const today = localIsoDay();
  const id = String(serial.id);
  const productId = str(serial['product_id']);
  const links = useErpResource(`entity:SerialNumber:trace-links:${id}`, async (signal) => {
    const [product, variant, warehouse, batch, order, sale, invoice] = await Promise.all([
      labelOf('Product', productId, signal),
      labelOf('ProductVariant', str(serial['product_variant_id']), signal),
      labelOf('Warehouse', str(serial['warehouse_id']), signal),
      labelOf('Batch', str(serial['batch_id']), signal),
      labelOf('PurchaseOrder', str(serial['purchase_order_id']), signal),
      labelOf('Sale', str(serial['sale_id']), signal),
      labelOf('Invoice', str(serial['invoice_id']), signal),
    ]);
    return { product, variant, warehouse, batch, order, sale, invoice };
  });
  const serialValue = str(serial['serial']);
  const movements = useErpResource(
    productId && serialValue && can('stockmovement:view')
      ? `entity:StockMovement:serial-trace:${productId}:${serialValue}`
      : null,
    (signal) => listSerialMovements(productId, serialValue, signal),
  );
  const {
    rows: events,
    controls,
    filtered,
  } = useTraceMovementFilters(
    serialEvents(serialValue, movements.data?.items ?? []),
    (event) => event,
    'Document number',
  );
  const status = STATUS[str(serial['status'])] ?? {
    label: str(serial['status']) || 'Unknown',
    tone: 'default' as const,
  };
  const warranty = WARRANTY[warrantyState(serial, today)];
  const warrantyDays = daysUntil(serial['warranty_end'], today);
  const l = links.data;

  const details = (
    <>
      <dl className="m-0 divide-y divide-edge px-3 py-1">
        {[
          ['Warehouse', l?.warehouse || '—'],
          ['Received', formatDateTime(str(serial['created_at'])) || '—'],
          ['Purchase order', l?.order || '—'],
          ['Batch', l?.batch || '—'],
          ['Sold on', l?.sale || l?.invoice || '—'],
          [
            'Warranty',
            serial['warranty_start'] || serial['warranty_end']
              ? `${dayOf(serial['warranty_start'])} – ${dayOf(serial['warranty_end'])}`
              : '—',
          ],
        ].map(([label, value]) => (
          <div key={label} className="flex items-baseline justify-between gap-3 py-1.5">
            <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
            <dd className={cn(chromeText.sm, 'm-0 truncate text-end text-ink')}>{value}</dd>
          </div>
        ))}
      </dl>
      <p className="flex flex-wrap gap-3 border-t border-edge px-3 py-2">
        <TextLink to={`${erpModulePath('inventory', 'serials')}?record=${encodeURIComponent(id)}`}>
          Edit notes and warranty
        </TextLink>
        {can('batch:view') && can('stockmovement:view') && str(serial['batch_id']) && (
          <TextLink
            to={`${erpModulePath('inventory', 'batch-trace')}?id=${encodeURIComponent(str(serial['batch_id']))}`}
          >
            Trace batch
          </TextLink>
        )}
        {can('purchaseorder:view') && str(serial['purchase_order_id']) && (
          <TextLink
            to={`${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(str(serial['purchase_order_id']))}`}
          >
            Purchase order
          </TextLink>
        )}
      </p>
      {str(serial['notes']) && (
        <p
          className={cn(
            chromeText.sm,
            'border-t border-edge px-3 py-2 whitespace-pre-line text-ink2',
          )}
        >
          {str(serial['notes'])}
        </p>
      )}
    </>
  );

  return (
    <ErpStack>
      <section
        aria-label="Serial"
        className="erp-band flex flex-wrap items-center gap-3 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
      >
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-10">
          <FingerprintIcon className="size-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.sm, 'font-mono font-semibold text-ink')}>
            {str(serial['serial'])}
          </p>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {l ? (
              <>
                <Link to={erpModulePath('catalog', `products/${productId}`)} className={linkCls}>
                  {l.product || 'Product'}
                </Link>
                {l.variant && ` · ${l.variant}`}
              </>
            ) : links.error ? (
              'Product details unavailable'
            ) : (
              'Loading…'
            )}
          </p>
        </div>
        <span className="flex flex-wrap gap-1.5">
          <Chip tone={status.tone} icon={null}>
            {status.label}
          </Chip>
          <Chip tone={warranty.tone} icon={null}>
            {warranty.label}
            {warrantyDays !== null && warrantyDays >= 0
              ? ` · ${countOf(warrantyDays, 'day')} left`
              : ''}
          </Chip>
        </span>
      </section>

      <SplitView
        inspectorTitle="Where it is and where it came from"
        inspector={details}
        inspectorResetKeys={[id]}
      >
        <ErpSection
          title="History"
          landmark
          resetKeys={[id]}
          description="Every stock movement that carried this unit, oldest first"
          count={movements.data && can('stockmovement:view') ? events.length : undefined}
          actions={
            movements.data &&
            can('stockmovement:view') && (
              <ReportCsvButton
                title={`Serial ${serialValue}`}
                label="Download movements"
                csvOnly
                header={['Serial', 'Date', 'Movement', 'Quantity', 'Warehouse', 'Document']}
                rows={() =>
                  events.map((e) => [
                    serialValue,
                    e.at,
                    movementType(e.kind).label,
                    e.quantity,
                    e.warehouse,
                    e.reference,
                  ])
                }
                disabled={events.length === 0 || movements.loading || Boolean(movements.error)}
              />
            )
          }
        >
          {can('stockmovement:view') && movements.data && controls}
          {!can('stockmovement:view') ? (
            <EmptyState
              icon={<FingerprintIcon />}
              title="The stock ledger is not visible to your role"
            />
          ) : !productId || !serialValue ? (
            <EmptyState
              icon={<FingerprintIcon />}
              title="A product and serial number are required to trace movements"
            />
          ) : movements.error && !movements.data ? (
            <LoadFailed
              title="Could not load its movements"
              error={movements.error}
              onRetry={movements.reload}
              bare
            />
          ) : !movements.data ? (
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              <Skeleton className="h-32" />
            </div>
          ) : (
            <ol
              className="flex flex-col px-[var(--erp-panel-pad,0.75rem)] py-2"
              aria-label="Movements of this unit, oldest first"
            >
              <li className="relative border-s border-edge ps-3 pb-2.5">
                <span
                  aria-hidden="true"
                  className="absolute -start-[3.5px] top-1.5 size-1.5 rounded-full bg-good"
                />
                <p className={cn(chromeText.sm, 'text-ink')}>Recorded</p>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  <Timestamp value={str(serial['created_at'])} />
                </p>
              </li>
              {movements.data.truncated && (
                <li className={cn(chromeText.xs, 'pb-2.5 text-ink3')}>
                  {`Older movements may be missing: only the newest ${formatQuantity(movements.data.items.length)} that mention this serial were read.`}
                </li>
              )}
              {events.map((e, i) => {
                const t = movementType(e.kind);
                const meta = [e.warehouse, e.reference].filter(Boolean).join(' · ');
                return (
                  <li
                    key={`${e.at}-${i}`}
                    className="relative border-s border-edge ps-3 pb-2.5 last:pb-0"
                  >
                    <span
                      aria-hidden="true"
                      data-tone={t.tone}
                      className="erp-dot absolute -start-[3.5px] top-1.5 size-1.5 rounded-full"
                    />
                    <p className={cn(chromeText.sm, 'text-ink')}>
                      {t.label}
                      <span
                        className={cn('erp-num ms-2', e.quantity >= 0 ? 'text-good' : 'text-warn')}
                      >
                        {`${e.quantity >= 0 ? '+' : '−'}${formatQuantity(Math.abs(e.quantity))}`}
                      </span>
                    </p>
                    <p className={cn(chromeText.xs, 'text-ink3')}>
                      <Timestamp value={e.at} />
                      {formatDateTime(e.at) && meta ? ' · ' : ''}
                      {meta}
                    </p>
                  </li>
                );
              })}
              {events.length === 0 && (
                <li className={cn(chromeText.xs, 'py-1 text-ink3')}>
                  {filtered ? 'No matching movements' : 'No stock movement names this serial.'}
                </li>
              )}
            </ol>
          )}
        </ErpSection>
      </SplitView>
    </ErpStack>
  );
}
