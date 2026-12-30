import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { BarChart3Icon, FileTextIcon, PackageCheckIcon, TrophyIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Meter,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatDate, formatMoney, showingOf } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/format';
import type { QuoteGroup, SupplierSpend } from '../lib/procurement';
import { refreshPurchasing } from '../lib/refresh';
import { PanelFailed, PanelLink, PanelSkeleton } from './parts';

const QUOTES_SHOWN = 5;

/** Received quotations grouped by RFQ, cheapest first, each awardable in place. */
export function QuotesToAward({
  groups,
  rfqs,
  loaded,
  error,
  onRetry,
  currency,
  canAward,
  canSeeRfqs,
}: {
  readonly groups: readonly QuoteGroup[];
  readonly rfqs: ReadonlyMap<string, ErpRecord> | undefined;
  readonly loaded: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly currency: string | undefined;
  readonly canAward: boolean;
  readonly canSeeRfqs: boolean;
}) {
  const toast = useToast();
  const [award, setAward] = useState<ErpRecord | null>(null);
  const [busy, setBusy] = useState(false);
  const awarding = useRef(false);
  const listRef = useRef<HTMLDivElement>(null);
  const supplierOf = (quote: ErpRecord) => str(quote['supplier_name']) || 'Supplier';

  const confirmAward = async () => {
    if (
      !award ||
      !canAward ||
      error ||
      awarding.current ||
      !groups.some((group) => group.quotes.includes(award))
    )
      return;
    awarding.current = true;
    setBusy(true);
    try {
      const result = await callErpFunction<{ order_number?: string }>('awardRfq', {
        rfq_id: award['rfq_id'],
        quotation_id: award.id,
      });
      toast.push(
        `Awarded${result?.order_number ? `; draft order ${result.order_number} raised` : '; a draft order was raised'}`,
        'success',
      );
      refreshPurchasing();
    } catch (err) {
      toast.push(errorText(err, 'The RFQ was not awarded.'), 'error');
      refreshPurchasing();
    } finally {
      awarding.current = false;
      setBusy(false);
      setAward(null);
    }
  };

  return (
    <ErpSection
      title={canAward ? 'Quotes to award' : 'Received quotes'}
      icon={FileTextIcon}
      landmark
      count={loaded && !error ? groups.length : undefined}
      description={
        loaded && groups.length > QUOTES_SHOWN
          ? `${showingOf(QUOTES_SHOWN, groups.length, 'RFQ')}, the latest first.`
          : undefined
      }
      actions={
        <PanelLink to={`${erpModulePath('purchasing', 'quotations')}?status=received`}>
          All quotations
        </PanelLink>
      }
    >
      <div ref={listRef} tabIndex={-1} className={cn(focusRing, 'rounded-b-[var(--radius)]')}>
        {error ? (
          <PanelFailed what="quotations" error={error} onRetry={onRetry} />
        ) : !loaded ? (
          <PanelSkeleton className="h-28" />
        ) : groups.length === 0 ? (
          <EmptyState
            icon={<FileTextIcon />}
            title="No quotes waiting"
            hint="Quotations suppliers send back for an RFQ wait here to be compared and awarded."
            action={
              canSeeRfqs ? (
                <PanelLink to={erpModulePath('purchasing', 'rfqs')}>
                  Requests for quotation
                </PanelLink>
              ) : undefined
            }
          />
        ) : (
          <ul className="m-0 list-none divide-y divide-edge p-0">
            {groups.slice(0, QUOTES_SHOWN).map((group) => {
              const rfq = canSeeRfqs ? rfqs?.get(group.rfqId) : undefined;
              const comparePath = erpModulePath('purchasing', `rfqs/${group.rfqId}`);
              return (
                <li
                  key={group.rfqId}
                  className="flex flex-col gap-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2.5"
                >
                  <p className={cn(chromeText.sm, 'm-0 flex items-baseline gap-2')}>
                    {canSeeRfqs ? (
                      <Link
                        to={comparePath}
                        className={cn(
                          focusRing,
                          'min-w-0 flex-1 truncate font-semibold text-ink hover:underline',
                        )}
                      >
                        {str(rfq?.['title']) || 'Request for quotation'}
                      </Link>
                    ) : (
                      <span className="min-w-0 flex-1 truncate font-semibold text-ink">
                        Request for quotation
                      </span>
                    )}
                    <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
                      {[str(rfq?.['rfq_number']), countOf(group.quotes.length, 'quote')]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                    {canSeeRfqs && <PanelLink to={comparePath}>Compare</PanelLink>}
                  </p>
                  <ul className="m-0 flex list-none flex-col gap-1 p-0">
                    {group.quotes.map((q) => {
                      const best = String(q.id) === group.cheapestId && group.quotes.length > 1;
                      const lead = num(q['lead_time_days']);
                      return (
                        <li
                          key={String(q.id)}
                          className={cn(
                            'flex flex-wrap items-center gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1',
                            best ? 'bg-goodbg' : 'bg-panel2',
                          )}
                        >
                          <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                            {supplierOf(q)}
                          </span>
                          {best && (
                            <Chip tone="good" icon={null}>
                              Lowest
                            </Chip>
                          )}
                          {lead > 0 && (
                            <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                              {countOf(lead, 'day')}
                            </span>
                          )}
                          <span
                            className={cn(chromeText.sm, 'erp-num min-w-20 font-medium text-ink')}
                          >
                            {formatMoney(num(q['total_amount']), str(q['currency']) || currency)}
                          </span>
                          {canAward && (
                            <Btn
                              variant="ghost"
                              size="xs"
                              disabled={busy}
                              data-print="hide"
                              aria-label={`Award to ${supplierOf(q)}`}
                              icon={<TrophyIcon className="size-3" />}
                              onClick={() => setAward(q)}
                            >
                              Award
                            </Btn>
                          )}
                        </li>
                      );
                    })}
                  </ul>
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <ConfirmDialog
        open={
          award !== null &&
          canAward &&
          !error &&
          groups.some((group) => group.quotes.includes(award))
        }
        title={award ? `Award to ${supplierOf(award)}?` : 'Award'}
        body={
          award
            ? `The RFQ goes to this quote (${formatMoney(num(award['total_amount']), str(award['currency']) || currency)}); the other quotes are marked not chosen, and a draft purchase order is raised for the supplier.`
            : ''
        }
        confirmLabel="Award and raise order"
        tone="primary"
        busy={busy}
        restoreFocusTo={listRef}
        onConfirm={() => void confirmAward()}
        onClose={() => setAward(null)}
      />
    </ErpSection>
  );
}

/** Suppliers ranked by ordered value in the latest orders. */
export function TopSuppliers({
  top,
  supplierName,
  loaded,
  error,
  onRetry,
  sampleNote,
  currency,
}: {
  readonly top: readonly SupplierSpend[];
  readonly supplierName: (supplierId: string) => string | undefined;
  readonly loaded: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  /** Shown under the ranking when it comes from a sample of the orders. */
  readonly sampleNote: string | undefined;
  readonly currency: string | undefined;
}) {
  const peak = Math.max(1, ...top.map((t) => t.total));
  return (
    <ErpSection
      title="Top suppliers"
      icon={BarChart3Icon}
      count={loaded && !error ? top.length : undefined}
      description={loaded ? sampleNote : undefined}
      padded
      actions={<PanelLink to={erpModulePath('purchasing', 'suppliers')}>All suppliers</PanelLink>}
    >
      {error && !loaded ? (
        <PanelFailed what="the latest orders" error={error} onRetry={onRetry} />
      ) : !loaded ? (
        <Skeleton className="h-32" />
      ) : top.length === 0 ? (
        <EmptyState
          title="No orders yet"
          hint="Suppliers rank here by what you order from them."
          action={<PanelLink to={erpModulePath('purchasing', 'orders')}>Purchase orders</PanelLink>}
        />
      ) : (
        <ol
          className="m-0 flex list-none flex-col gap-1.5 p-0"
          aria-label="Suppliers by ordered value"
        >
          {top.map((t) => {
            const name = supplierName(t.supplierId) ?? 'Supplier';
            const value = formatMoney(t.total, currency);
            const last = isoDayOf(t.lastOrdered);
            return (
              <li key={t.supplierId}>
                <Link
                  to={erpModulePath('purchasing', `suppliers/${t.supplierId}`)}
                  className={cn(
                    focusRing,
                    '-mx-1.5 flex flex-col gap-1 rounded-[calc(var(--radius)-2px)] px-1.5 py-1 hover:bg-panel2',
                  )}
                >
                  <span className="flex min-w-0 items-baseline gap-2">
                    <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                      {name}
                    </span>
                    <span className={cn(chromeText.sm, 'erp-num font-medium text-ink')}>
                      {value}
                    </span>
                  </span>
                  <Meter
                    value={t.total / peak}
                    max={1}
                    tone="accent"
                    height={4}
                    label={`${name}: ${value}`}
                  />
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    {`${countOf(t.orders, 'order')} · last `}
                    {last ? <Timestamp value={last} show="short" /> : '—'}
                  </span>
                </Link>
              </li>
            );
          })}
        </ol>
      )}
    </ErpSection>
  );
}

/** The latest goods receipts, as a grid of small cards. */
export function LatestDeliveries({
  receipts,
  error,
  onRetry,
  currency,
  canReceive,
}: {
  readonly receipts: readonly ErpRecord[] | undefined;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly currency: string | undefined;
  readonly canReceive: boolean;
}) {
  return (
    <ErpSection
      title="Latest deliveries"
      icon={PackageCheckIcon}
      count={receipts && !error ? receipts.length : undefined}
      description="The latest goods received against purchase orders."
      padded
      actions={<PanelLink to={erpModulePath('inventory', 'receipts')}>Goods receipts</PanelLink>}
    >
      {error ? (
        <PanelFailed what="receipts" error={error} onRetry={onRetry} />
      ) : !receipts ? (
        <Skeleton className="h-24" />
      ) : receipts.length === 0 ? (
        <EmptyState
          icon={<PackageCheckIcon />}
          title="Nothing received yet"
          hint="Goods received against purchase orders show here."
          action={
            canReceive ? (
              <PanelLink to={erpModulePath('inventory', 'receive')}>Receive goods</PanelLink>
            ) : undefined
          }
        />
      ) : (
        <ErpGrid as="ul" min="15rem" label="Latest goods receipts">
          {receipts.map((r) => (
            <li
              key={String(r.id)}
              className="flex items-center gap-2 rounded-[calc(var(--radius)-2px)] border border-edge bg-panel2 px-2.5 py-2"
            >
              <span aria-hidden="true" className="erp-chip size-7">
                <PackageCheckIcon className="size-3.5" />
              </span>
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {str(r['receipt_number']) || 'Goods receipt'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {[
                    str(r['supplier_name']),
                    str(r['warehouse_name']),
                    formatDate(r['received_at'], { year: false }),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              {num(r['invoice_amount']) > 0 && (
                <span className={cn(chromeText.sm, 'erp-num text-ink2')}>
                  {formatMoney(num(r['invoice_amount']), str(r['currency']) || currency)}
                </span>
              )}
            </li>
          ))}
        </ErpGrid>
      )}
    </ErpSection>
  );
}
