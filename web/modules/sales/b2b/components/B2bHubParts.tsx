import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent, monthLabel } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { ErpGrid } from '@erp/components/PageKit';
import type { ExpiryBucket, MonthEnding, TierSummary } from '../lib/b2bHub';

type Money = (value: number) => string;

const BUCKET_TONE: Readonly<Partial<Record<ExpiryBucket['key'], string>>> = {
  past: 'text-bad',
  '30': 'text-warn',
  '90': 'text-warn',
};

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(CELL, 'erp-num font-medium');

/** Active contracts ending in each of the months ahead, as bars. */
export function EndingByMonth({
  months,
  money,
  compact,
}: {
  readonly months: readonly MonthEnding[];
  readonly money: Money;
  readonly compact: Money;
}) {
  const peak = Math.max(1, ...months.map((m) => m.count));
  return (
    <ol
      aria-label="Active contracts ending per month"
      className="m-0 grid list-none grid-cols-6 gap-1.5 p-0 md:grid-cols-12"
    >
      {months.map((m) => (
        <li key={m.month} className="flex flex-col items-center gap-1">
          <span aria-hidden="true" className={cn(chromeText.xs, 'text-ink2 tabular-nums')}>
            {m.count ? formatCount(m.count) : ''}
          </span>
          <span className="flex h-20 w-full items-end overflow-hidden rounded bg-panel2">
            <span
              aria-hidden="true"
              className="w-full rounded-t bg-[linear-gradient(180deg,var(--eh-2),var(--eh))]"
              style={{ height: `${m.count ? Math.max(6, (m.count / peak) * 100) : 0}%` }}
            />
          </span>
          <span className={cn(chromeText.xs, 'text-ink3')}>{m.label}</span>
          <span className="sr-only">{`${countOf(m.count, 'contract')}, ${money(m.value)}`}</span>
          {m.value > 0 && (
            <span aria-hidden="true" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
              {compact(m.value)}
            </span>
          )}
        </li>
      ))}
    </ol>
  );
}

/** The same months as a table: each month with its contract count and value, and their total. */
export function EndingByMonthTable({
  months,
  money,
}: {
  readonly months: readonly MonthEnding[];
  readonly money: Money;
}) {
  const count = months.reduce((sum, m) => sum + m.count, 0);
  const value = months.reduce((sum, m) => sum + m.value, 0);
  return (
    <div className="overflow-x-auto">
      <table aria-label="Active contracts ending per month" className="w-full border-collapse">
        <thead>
          <tr className={cn(chromeText.xs, 'text-ink3')}>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              Month
            </th>
            <th scope="col" className={HEAD}>
              Contracts
            </th>
            <th scope="col" className={HEAD}>
              Value
            </th>
          </tr>
        </thead>
        <tbody>
          {months.map((m) => (
            <tr
              key={m.month}
              className={cn(
                chromeText.sm,
                'border-t border-edge',
                m.count === 0 ? 'text-ink3' : 'text-ink',
              )}
            >
              <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                {monthLabel(m.month, 'long')}
              </th>
              <td className={cn(CELL, 'erp-num')}>{m.count ? formatCount(m.count) : '—'}</td>
              <td className={cn(CELL, 'erp-num')}>{m.value ? money(m.value) : '—'}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className={cn(chromeText.sm, 'border-t border-edge2 font-semibold text-ink')}>
            <th scope="row" className={cn(CELL, 'text-start font-semibold')}>
              Total
            </th>
            <td className={cn(CELL, 'erp-num')}>{formatCount(count)}</td>
            <td className={cn(CELL, 'erp-num')}>{money(value)}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

/** How many active contracts end in each window, the urgent ones toned. */
export function ExpiryBuckets({
  buckets,
  compact,
}: {
  readonly buckets: readonly ExpiryBucket[];
  readonly compact: Money;
}) {
  return (
    <ErpGrid as="dl" fit min="8.5rem" label="Active contracts by when their term ends">
      {buckets.map((bucket) => (
        <div key={bucket.key} className="rounded border border-edge px-2.5 py-1.5">
          <dt className={cn(chromeText.xs, 'truncate text-ink3')}>{bucket.label}</dt>
          <dd
            className={cn(
              chromeText.sm,
              'm-0 font-semibold tabular-nums',
              bucket.count > 0 ? (BUCKET_TONE[bucket.key] ?? 'text-ink') : 'text-ink3',
            )}
          >
            {formatCount(bucket.count)}
          </dd>
          {bucket.value > 0 && (
            <dd className={cn(chromeText.xs, 'm-0 truncate text-ink3 tabular-nums')}>
              {compact(bucket.value)}
            </dd>
          )}
        </div>
      ))}
    </ErpGrid>
  );
}

/** Contracts to renew: customer, contract number, when the term ends, and its value. */
export function RenewList({
  rows,
  names,
  today,
  currency,
}: {
  readonly rows: readonly ErpRecord[];
  readonly names: ReadonlyMap<string, string>;
  readonly today: string;
  readonly currency: string | undefined;
}) {
  const list = erpModulePath('b2b', 'contracts');
  return (
    <ul aria-label="Contracts to renew" className="m-0 flex list-none flex-col p-0">
      {rows.map((row) => {
        const id = String(row.id ?? '');
        const end = isoDayOf(row['end_date']) ?? '';
        const past = end !== '' && end < today;
        return (
          <li key={id}>
            <Link
              to={`${list}?record=${encodeURIComponent(id)}`}
              className={cn(
                focusRing,
                'flex min-h-8 items-center gap-2.5 rounded px-1.5 py-[var(--erp-cell-y,0.4rem)] hover:bg-panel2',
              )}
            >
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                  {names.get(String(row['customer_id'] ?? '')) ?? 'Customer'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {String(row['contract_number'] ?? '')}
                </span>
              </span>
              <StatusChip
                option={{
                  value: past ? 'ended' : 'ending',
                  label: past ? `Ended ${dayMediumLabel(end)}` : `Ends ${dayMediumLabel(end)}`,
                  tone: past ? 'bad' : 'warn',
                }}
              />
              <span className={cn(chromeText.sm, 'erp-num w-24 shrink-0 text-ink')}>
                {formatMoney(
                  Number(row['contract_value']) || 0,
                  String(row['currency'] ?? '').trim() || currency,
                )}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/** Each tier's discount and minimum order, with the active contracts priced on it. */
export function TierTable({
  tiers,
  money,
  compact,
}: {
  readonly tiers: readonly TierSummary[];
  readonly money: Money;
  readonly compact: Money;
}) {
  const tiersPath = erpModulePath('b2b', 'tiers');
  return (
    <div className="overflow-x-auto">
      <table aria-label="Tier pricing" className="w-full border-collapse">
        <thead>
          <tr className={cn(chromeText.xs, 'text-ink3')}>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              Tier
            </th>
            <th scope="col" className={HEAD}>
              Discount
            </th>
            <th scope="col" className={HEAD}>
              Min. order
            </th>
            <th scope="col" className={HEAD}>
              Contracts
            </th>
            <th scope="col" className={HEAD}>
              Value
            </th>
          </tr>
        </thead>
        <tbody>
          {tiers.map((tier) => (
            <tr
              key={tier.id}
              className={cn(chromeText.sm, 'border-t border-edge', !tier.active && 'text-ink3')}
            >
              <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                <Link
                  to={`${tiersPath}?record=${encodeURIComponent(tier.id)}`}
                  className={cn(focusRing, 'rounded text-ink hover:underline')}
                >
                  {tier.name}
                </Link>
                {tier.code && (
                  <span className={cn(chromeText.xs, 'ms-1.5 font-mono text-ink3')}>
                    {tier.code}
                  </span>
                )}
              </th>
              <td className={cn(CELL, 'erp-num font-medium text-[var(--eh-ink)]')}>
                {formatPercent(tier.discount, 2)}
              </td>
              <td className={cn(CELL, 'erp-num')}>
                {!tier.minOrder
                  ? '—'
                  : tier.currency
                    ? formatMoney(tier.minOrder, tier.currency)
                    : money(tier.minOrder)}
              </td>
              <td className={cn(CELL, 'erp-num')}>{formatCount(tier.contracts)}</td>
              <td className={cn(CELL, 'erp-num')}>{compact(tier.value)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
