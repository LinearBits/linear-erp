import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { Timestamp } from '@erp/components/Timestamp';

/** Where a promotion's rules and targeting are edited. */
export const rulesPath = (row: ErpRecord) =>
  `${erpModulePath('promotions', 'rules')}?id=${encodeURIComponent(String(row.id ?? ''))}`;

/**
 * A promotion's start or end as its calendar day ("Nov 18, 2026"; "Nov 18"
 * when `short`, for a day close at hand); nothing when unset.
 */
export function PromoDay({
  value,
  short = false,
}: {
  readonly value: unknown;
  readonly short?: boolean | undefined;
}) {
  return short ? (
    <Timestamp value={isoDayOf(value)} show="short" />
  ) : (
    <Timestamp value={value} show="day" />
  );
}

/** A promotion's name over its rule (and coupon code); it opens the promotion's rules. */
export function PromoRow({
  row,
  rule,
  meta,
  badge,
}: {
  readonly row: ErpRecord;
  readonly rule: string;
  /** A short note at the end of the row, such as when it ends. */
  readonly meta?: ReactNode;
  readonly badge?: ReactNode;
}) {
  return (
    <li>
      <Link
        to={rulesPath(row)}
        className={cn(focusRing, 'flex items-center gap-2 rounded px-1.5 py-1.5 hover:bg-panel2')}
      >
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate text-ink')}>
            {String(row['name'] ?? 'Promotion')}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {[
              rule,
              row['requires_coupon_code'] === true
                ? `code ${String(row['coupon_code'] ?? '')}`
                : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
        {meta && (
          <span className={cn(chromeText.xs, 'shrink-0 whitespace-nowrap text-ink3 tabular-nums')}>
            {meta}
          </span>
        )}
        {badge}
      </Link>
    </li>
  );
}
