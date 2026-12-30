import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ReceiptTextIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { priceText, useMembershipPeriods, type MembershipPeriod } from '../lib/membershipSale';

function standing(period: MembershipPeriod, today: string) {
  if (period.reversed) return 'Reversed';
  if (!period.started) return 'Awaiting invoice';
  if (period.starts_on > today) return 'Upcoming';
  return period.ends_on < today ? 'Ended' : 'Current';
}

/** What a member paid for, the newest first, each with its invoice. */
export function MemberPeriodsPanel({ memberId }: { readonly memberId: string }) {
  return <Periods key={memberId} memberId={memberId} />;
}

function Periods({ memberId }: { readonly memberId: string }) {
  const can = useErpCan();
  const maySeeInvoice = can('invoices:view');
  const periods = useMembershipPeriods(memberId);
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const today = localIsoDay();
  const needle = query.trim().toLowerCase();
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
  const history = periods.data.periods;
  if (history.length === 0) {
    return (
      <EmptyState
        className="py-4"
        icon={<ReceiptTextIcon />}
        title="Nothing sold yet"
        hint="Renew this membership to bill its next period."
      />
    );
  }
  const rows = history.filter((period) => {
    if (status && standing(period, today) !== status) return false;
    return [
      period.tier_name,
      period.starts_on,
      period.ends_on,
      maySeeInvoice ? period.invoice_number : '',
    ].some((value) => value?.toLowerCase().includes(needle));
  });
  const totals = new Map<string, number>();
  for (const period of rows) {
    if (period.started && !period.reversed) {
      totals.set(period.currency, (totals.get(period.currency) ?? 0) + period.price);
    }
  }
  return (
    <div className="space-y-3">
      {periods.lastError && (
        <RefreshFailed
          quiet
          what="the latest periods"
          error={periods.lastError}
          onRetry={periods.reload}
        />
      )}
      <div className="flex flex-wrap items-center gap-2">
        <SearchField
          label="Find a paid period"
          placeholder={maySeeInvoice ? 'Tier, invoice or date' : 'Tier or date'}
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          clearLabel="Clear period search"
          className="min-w-40 flex-1"
        />
        <select
          className={cn(INPUT_CLS, 'w-auto')}
          aria-label="Period status"
          value={status}
          onChange={(event) => setStatus(event.target.value)}
        >
          <option value="">All periods</option>
          {['Current', 'Upcoming', 'Awaiting invoice', 'Ended', 'Reversed'].map((label) => (
            <option key={label} value={label}>
              {label}
            </option>
          ))}
        </select>
        <ReportCsvButton
          title="Membership periods"
          label="Download periods"
          csvOnly
          disabled={rows.length === 0 || periods.loading}
          header={[
            'From',
            'Through',
            'Tier',
            'Status',
            'Price before tax',
            'Currency',
            ...(maySeeInvoice ? ['Invoice'] : []),
          ]}
          rows={() =>
            rows.map((period) => [
              period.starts_on,
              period.ends_on,
              period.tier_name,
              standing(period, today),
              period.price,
              period.currency,
              ...(maySeeInvoice ? [period.invoice_number] : []),
            ])
          }
        />
      </div>
      {totals.size > 0 && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Started periods before tax:{' '}
          {[...totals].map(([currency, total]) => formatMoney(total, currency)).join(' · ')}
        </p>
      )}
      {rows.length === 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <p role="status" className={cn(chromeText.sm, 'text-ink3')}>
            No matching periods.
          </p>
          <Btn
            size="sm"
            variant="quiet"
            onClick={() => {
              setQuery('');
              setStatus('');
            }}
          >
            Clear filters
          </Btn>
        </div>
      )}
      <ul aria-label="Paid periods" className="m-0 flex list-none flex-col gap-1.5 p-0">
        {rows.map((period) => {
          const note = period.reversed
            ? 'Taken back with its invoice'
            : period.started
              ? standing(period, today)
              : 'Starts when its invoice is issued';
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
              {period.invoice_id && maySeeInvoice ? (
                <Link
                  to={`${erpModulePath('sales', 'invoices')}?record=${encodeURIComponent(period.invoice_id)}`}
                  className={cn(focusRing, chromeText.xs, 'rounded-sm text-ink underline')}
                >
                  {name}
                </Link>
              ) : null}
              <span className={cn(chromeText.xs, 'basis-full text-ink3')}>{note}</span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
