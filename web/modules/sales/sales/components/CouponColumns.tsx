import { chromeText, cn, Meter } from '@linearbits/sdk/ui';
import type { DataTableColumn, SortValue } from '@erp/components/DataTable';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { COUPON_STATE, discountRule, type CouponUsage } from '../lib/coupons';
import { text } from '../lib/documents';
import { percent } from '../lib/format';

export interface CouponRow {
  readonly record: ErpRecord;
  readonly usage: CouponUsage;
  readonly redeemed: number;
  readonly discount: number;
}

/** Uses against the limit ("3 of 10", "3 · no limit"). */
export function usedLabel(usage: CouponUsage): string {
  return usage.cap
    ? `${formatCount(usage.uses)} of ${formatCount(usage.cap)}`
    : `${formatCount(usage.uses)} · no limit`;
}

const SORT_KEYS: Readonly<Record<string, (row: CouponRow) => number | string>> = {
  code: (row) => text(row.record['code']),
  uses: (row) => row.usage.uses,
  redeemed: (row) => row.redeemed,
  discount: (row) => row.discount,
};

/** The rows in the order a column header asks for; as given otherwise. */
export function sortCouponRows(rows: readonly CouponRow[], sort: SortValue): readonly CouponRow[] {
  return sortRowsBy(rows, sort, SORT_KEYS);
}

/** The coupon usage table's columns. */
export function couponColumns(
  money: (value: number) => string,
  redeemedHeader: string,
  available: boolean,
): DataTableColumn<CouponRow>[] {
  return [
    {
      key: 'code',
      header: 'Code',
      sortable: true,
      render: (row) => (
        <span className="flex flex-col">
          <span className="font-mono font-medium text-ink">{text(row.record['code'])}</span>
          {text(row.record['name']) && (
            <span className={cn(chromeText.xs, 'text-ink3')}>{text(row.record['name'])}</span>
          )}
        </span>
      ),
    },
    {
      key: 'rule',
      header: 'Discount',
      render: (row) => discountRule(row.record, money),
    },
    {
      key: 'uses',
      header: 'Used',
      sortable: true,
      render: (row) => (
        <span className="flex min-w-28 flex-col gap-1">
          <span className={cn(chromeText.xs, 'text-ink2 tabular-nums')}>
            {usedLabel(row.usage)}
          </span>
          {row.usage.fill !== null && (
            <Meter
              value={row.usage.fill}
              max={1}
              height={4}
              tone={row.usage.fill >= 0.8 ? 'warn' : 'good'}
              label={`${percent(row.usage.fill)} used`}
            />
          )}
        </span>
      ),
    },
    {
      key: 'redeemed',
      header: redeemedHeader,
      align: 'right',
      sortable: available,
      render: (row) => (
        <span className="erp-num">{available ? formatCount(row.redeemed) : '—'}</span>
      ),
    },
    {
      key: 'discount',
      header: 'Discount given',
      align: 'right',
      sortable: available,
      render: (row) => <span className="erp-num">{available ? money(row.discount) : '—'}</span>,
    },
    {
      key: 'state',
      header: 'State',
      render: (row) => (
        <StatusChip option={{ value: row.usage.state, ...COUPON_STATE[row.usage.state] }} />
      ),
    },
  ];
}
