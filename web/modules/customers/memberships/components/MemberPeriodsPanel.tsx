import { Link } from 'react-router-dom';
import { ReceiptText } from 'lucide-react';
import type { RecordExtensionProps } from '@linearbits/sdk';
import { chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel } from '@erp/kit/days';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { priceText, useMembershipPeriods, type MembershipPeriod } from '../lib/membershipSale';

function standing(period: MembershipPeriod): string {
  if (period.reversed) return 'Taken back with its invoice';
  return period.started ? '' : 'Starts when its invoice is issued';
}

/** What a member paid for, the newest first, each with its invoice. */
export default function MemberPeriodsPanel({ recordId }: RecordExtensionProps) {
  const can = useErpCan();
  const periods = useMembershipPeriods(recordId);
  if (periods.error && !periods.data) {
    return (
      <LoadFailed
        bare
        title="Could not load the paid periods."
        error={periods.error}
        onRetry={periods.reload}
      />
    );
  }
  if (!periods.data) return <Skeleton className="h-16 w-full" ariaLabel="Loading paid periods" />;
  if (periods.data.periods.length === 0) {
    return (
      <EmptyState
        className="py-4"
        icon={<ReceiptText />}
        title="Nothing sold yet"
        hint="Renew this membership to bill its next period."
      />
    );
  }
  return (
    <ul aria-label="Paid periods" className="m-0 flex list-none flex-col gap-1.5 p-0">
      {periods.data.periods.map((period) => {
        const note = standing(period);
        const name = period.invoice_number ? `Invoice ${period.invoice_number}` : 'Invoice';
        return (
          <li key={period.period_id} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
            <span
              className={cn(
                chromeText.sm,
                'min-w-0 flex-1 text-ink',
                period.reversed && 'text-ink3 line-through',
              )}
            >
              {`${dayMediumLabel(period.starts_on)} to ${dayMediumLabel(period.ends_on)}`}
              {period.tier_name && <span className="text-ink3">{` · ${period.tier_name}`}</span>}
            </span>
            <span className={cn(chromeText.xs, 'erp-num text-ink2')}>
              {priceText(period.price, period.currency)}
            </span>
            {period.invoice_id && can('invoices:view') ? (
              <Link
                to={`${erpModulePath('sales', 'invoices')}?record=${encodeURIComponent(period.invoice_id)}`}
                className={cn(focusRing, chromeText.xs, 'rounded-sm text-ink underline')}
              >
                {name}
              </Link>
            ) : null}
            {note && <span className={cn(chromeText.xs, 'basis-full text-ink3')}>{note}</span>}
          </li>
        );
      })}
    </ul>
  );
}
