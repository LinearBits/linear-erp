import { cn } from '@linearbits/sdk/ui';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import type { DataTableColumn } from '@erp/components/DataTable';
import type { ReviewLine } from '../lib/countReview';

export const COUNT_STATUS: Record<
  string,
  { label: string; tone: 'default' | 'accent' | 'warn' | 'good' | 'bad' }
> = {
  draft: { label: 'Draft', tone: 'default' },
  in_progress: { label: 'Counting', tone: 'accent' },
  completed: { label: 'Awaiting approval', tone: 'warn' },
  approved: { label: 'Approved', tone: 'good' },
  cancelled: { label: 'Cancelled', tone: 'bad' },
};

export const COUNT_TYPE_LABEL: Record<string, string> = {
  full_count: 'Full count',
  cycle_count: 'Cycle count',
  spot_check: 'Spot check',
};

/** A count's lines: the item, what the books say, what was counted, and the difference at cost. */
export function reviewColumns(currency: string | undefined): DataTableColumn<ReviewLine>[] {
  return [
    {
      key: 'name',
      sortable: true,
      header: 'Item',
      render: (r) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">
            {r.name}
            {r.variant && <span className="text-ink3">{` · ${r.variant}`}</span>}
          </span>
          {r.sku && <span className="font-mono text-ink3">{r.sku}</span>}
          {r.added && <span className="text-ink3">Found, not expected here</span>}
          {r.units.map((unit) => (
            <span key={unit} className="wrap-anywhere text-ink2">
              {unit}
            </span>
          ))}
        </span>
      ),
    },
    {
      key: 'expected',
      sortable: true,
      header: 'Books',
      align: 'right',
      render: (r) =>
        r.expected === null ? '—' : <span className="erp-num">{formatQuantity(r.expected)}</span>,
    },
    {
      key: 'counted',
      sortable: true,
      header: 'Counted',
      align: 'right',
      render: (r) =>
        r.counted === null ? (
          <span className="text-ink3">Not counted</span>
        ) : (
          <span className="erp-num">{formatQuantity(r.counted)}</span>
        ),
    },
    {
      key: 'variance',
      sortable: true,
      header: 'Difference',
      align: 'right',
      render: (r) =>
        r.variance === null ? (
          '—'
        ) : r.variance === 0 ? (
          <span className="text-good">Matches</span>
        ) : (
          <span className={cn('erp-num font-semibold', r.variance > 0 ? 'text-warn' : 'text-bad')}>
            {`${r.variance > 0 ? '+' : '−'}${formatQuantity(Math.abs(r.variance))}`}
          </span>
        ),
    },
    {
      key: 'value',
      sortable: true,
      header: 'At cost',
      align: 'right',
      render: (r) =>
        r.variance && r.cost > 0 ? (
          <span className="erp-num">{formatMoney(r.variance * r.cost, currency)}</span>
        ) : (
          '—'
        ),
    },
  ];
}
