import { BarChart3Icon, MailIcon, PackageCheckIcon, PhoneIcon, UserRoundIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatDate, formatMoney, monthLabel } from '@erp/kit/format';
import { monogram, str } from '@erp/kit/supplyStock';
import { ErpSection } from '@erp/components/PageKit';
import { chipTone, optionOf, PAYMENT_TERMS, VENDOR_STATUSES } from '../lib/options';
import type { MonthSpend } from '../lib/procurement';
import { LIST_ROW, PanelFailed, PanelSkeleton } from './parts';

/** The supplier's identity and how to reach them. */
export function SupplierBand({
  vendor,
  name,
  currency,
}: {
  readonly vendor: ErpRecord;
  readonly name: string;
  readonly currency: string | undefined;
}) {
  const statusValue = str(vendor['status']);
  const status = optionOf(VENDOR_STATUSES, statusValue);
  const terms = optionOf(PAYMENT_TERMS, str(vendor['payment_terms']))?.label;
  const contact = str(vendor['contact_name']);
  const email = str(vendor['email']);
  const phone = str(vendor['phone']);
  const contactLink = cn(
    focusRing,
    'inline-flex items-center gap-1 hover:text-ink hover:underline',
  );
  return (
    <section
      aria-label="Contact"
      className="erp-band flex flex-wrap items-center gap-3 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
    >
      <span aria-hidden="true" className="erp-chip erp-chip--solid size-12 text-base font-semibold">
        {monogram(name)}
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <p className={cn(chromeText.xs, 'm-0 flex flex-wrap items-center gap-2 text-ink3')}>
          <Chip tone={chipTone(status?.tone)} icon={null}>
            {status?.label ?? (statusValue || 'Active')}
          </Chip>
          {terms && <span>{terms}</span>}
          {currency && <span>{currency}</span>}
        </p>
        <p
          className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-x-4 gap-y-1 text-ink2')}
        >
          {contact && (
            <span className="inline-flex items-center gap-1">
              <UserRoundIcon aria-hidden="true" className="size-3.5 text-ink3" />
              {contact}
            </span>
          )}
          {email && (
            <a href={`mailto:${email}`} className={contactLink}>
              <MailIcon aria-hidden="true" className="size-3.5 text-ink3" />
              {email}
            </a>
          )}
          {phone && (
            <a href={`tel:${phone.replace(/[^\d+]/g, '')}`} className={contactLink}>
              <PhoneIcon aria-hidden="true" className="size-3.5 text-ink3" />
              {phone}
            </a>
          )}
        </p>
      </div>
    </section>
  );
}

/**
 * Ordered value per month as bars, oldest first. The months come from the
 * supplier's orders, so a failed read stays quiet here: the orders list
 * announces it and offers the retry.
 */
export function MonthlySpend({
  months,
  currency,
  loaded,
  error,
}: {
  readonly months: readonly MonthSpend[];
  readonly currency: string | undefined;
  readonly loaded: boolean;
  /** The orders read failed. */
  readonly error: string | null;
}) {
  const peak = Math.max(1, ...months.map((mo) => mo.total));
  return (
    <ErpSection
      title="Ordered per month"
      icon={BarChart3Icon}
      description="The last six months, cancelled and rejected orders left out."
      padded
    >
      {error && !loaded ? (
        <PanelFailed quiet what="their orders" error={error} />
      ) : !loaded ? (
        <Skeleton className="h-32" />
      ) : months.every((mo) => mo.total === 0) ? (
        <EmptyState
          icon={<BarChart3Icon />}
          title="Nothing ordered in six months"
          hint="Orders raised with this supplier chart here by month."
        />
      ) : (
        <ol
          className="m-0 flex h-36 list-none items-end gap-1.5 p-0"
          aria-label="Value ordered in each of the last six months"
        >
          {months.map((mo) => (
            <li
              key={mo.month}
              className="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1"
            >
              <span className="sr-only">{`${monthLabel(mo.month, 'long')}: ${formatMoney(mo.total, currency)}, ${countOf(mo.orders, 'order')}`}</span>
              <span aria-hidden="true" className={cn(chromeText.tight, 'tabular-nums text-ink3')}>
                {mo.total > 0 ? formatMoney(mo.total, currency, true) : ''}
              </span>
              <span
                aria-hidden="true"
                className="w-full max-w-8 rounded-t-sm bg-[linear-gradient(180deg,var(--eh-2,var(--accent)),var(--eh,var(--accent)))]"
                style={{
                  height: `${Math.max(2, (mo.total / peak) * 100)}%`,
                  opacity: mo.total > 0 ? 1 : 0.25,
                }}
              />
              <span aria-hidden="true" className={cn(chromeText.tight, 'text-ink3')}>
                {monthLabel(mo.month, 'axis')}
              </span>
            </li>
          ))}
        </ol>
      )}
    </ErpSection>
  );
}

/** Goods received on the supplier's orders. */
export function SupplierDeliveries({
  receipts,
  error,
  onRetry,
  quiet = false,
  ordersLoaded,
  hasOrders,
}: {
  readonly receipts: readonly ErpRecord[] | undefined;
  readonly error: string | null;
  /** Reads the receipts again. */
  readonly onRetry: () => void;
  /**
   * The failure is the orders read, which the orders list already announced
   * with its own retry.
   */
  readonly quiet?: boolean | undefined;
  /** Deliveries are read for the supplier's orders, so they wait for those. */
  readonly ordersLoaded: boolean;
  readonly hasOrders: boolean;
}) {
  return (
    <ErpSection
      title="Deliveries"
      icon={PackageCheckIcon}
      count={receipts && !error ? receipts.length : undefined}
    >
      {error ? (
        <PanelFailed
          quiet={quiet}
          what="deliveries"
          error={error}
          onRetry={quiet ? undefined : onRetry}
        />
      ) : !ordersLoaded ? (
        <PanelSkeleton className="h-24" />
      ) : !hasOrders ? (
        <EmptyState
          icon={<PackageCheckIcon />}
          title="Nothing received yet"
          hint="Goods received on orders from this supplier list here."
        />
      ) : !receipts ? (
        <PanelSkeleton className="h-24" />
      ) : receipts.length === 0 ? (
        <EmptyState
          icon={<PackageCheckIcon />}
          title="Nothing received on their orders yet"
          hint="Receipts show here once their goods are booked in."
        />
      ) : (
        <ul
          className="m-0 list-none divide-y divide-edge p-0"
          aria-label="Goods received on their orders"
        >
          {receipts.map((r) => (
            <li key={String(r.id)} className={LIST_ROW}>
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {str(r['receipt_number']) || 'Goods receipt'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {[str(r['po_number']), str(r['warehouse_name']), formatDate(r['received_at'])]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              {r['discrepancy_noted'] === true && (
                <Chip tone="warn" icon={null}>
                  Discrepancy
                </Chip>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
