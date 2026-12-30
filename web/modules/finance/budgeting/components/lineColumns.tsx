import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { isRevenueLine, type BudgetLineView } from '../lib/budgetVsActual';
import {
  accountLedgerPath,
  LINE_HEALTH,
  lineHealthLabel,
  percent,
  periodLabel,
} from '../lib/presentation';

/** The `YYYY-MM-DD` day of an ISO date or timestamp. */
export const isoDay = (iso: string): string => iso.slice(0, 10);

/** The budget-against-actual table's columns; every one sorts. */
export function budgetLineColumns(
  money: (value: number) => string,
): DataTableColumn<BudgetLineView>[] {
  return [
    {
      key: 'line',
      header: 'Budget line',
      sortable: true,
      render: (l) => (
        <span className="flex min-w-0 flex-col leading-tight">
          <span className="truncate font-medium text-ink">{l.label}</span>
          <span className={cn(chromeText.tight, 'text-ink3 tabular-nums')}>
            {periodLabel(isoDay(l.period_start), isoDay(l.period_end))}
          </span>
        </span>
      ),
    },
    {
      key: 'account',
      header: 'Account',
      sortable: true,
      render: (l) => (
        <Link
          to={accountLedgerPath(l.account_id, isoDay(l.period_start), isoDay(l.period_end))}
          className={cn(focusRing, 'rounded text-[var(--eh-ink,var(--accent))] hover:underline')}
          aria-label={`Ledger of ${l.account} over the line's period`}
        >
          {l.account}
        </Link>
      ),
    },
    {
      key: 'budgeted',
      header: 'Budgeted',
      align: 'right',
      sortable: true,
      render: (l) => <span className="erp-num">{money(l.budgeted)}</span>,
    },
    {
      key: 'actual',
      header: 'Actual',
      align: 'right',
      sortable: true,
      render: (l) => <span className="erp-num">{money(l.actual)}</span>,
    },
    {
      key: 'variance',
      header: 'Budget less actual',
      align: 'right',
      sortable: true,
      render: (l) => <span className="erp-num">{money(l.variance)}</span>,
    },
    {
      key: 'encumbered',
      header: 'On order',
      align: 'right',
      sortable: true,
      render: (l) =>
        l.encumbered ? (
          <span className="erp-num">{money(l.encumbered)}</span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'available',
      header: 'Left',
      align: 'right',
      sortable: true,
      render: (l) => (
        <span
          className={cn(
            'erp-num font-medium',
            l.available < 0 && !isRevenueLine(l) ? 'text-bad' : 'text-ink',
          )}
        >
          {money(l.available)}
        </span>
      ),
    },
    {
      key: 'used',
      header: 'Used',
      sortable: true,
      render: (l) => (
        <span className="flex min-w-24 flex-col gap-1">
          <span className={cn(chromeText.tight, 'flex justify-between gap-2')}>
            <Chip tone={LINE_HEALTH[l.health].tone} icon={null}>
              {lineHealthLabel(l)}
            </Chip>
            <span className="erp-num text-ink2">{percent(l.usedPct)}</span>
          </span>
          <Meter
            value={Math.min(l.usedPct, 100)}
            max={100}
            tone={LINE_HEALTH[l.health].tone}
            height={4}
            label={`${l.label}: ${percent(l.usedPct)} used`}
          />
        </span>
      ),
    },
  ];
}
