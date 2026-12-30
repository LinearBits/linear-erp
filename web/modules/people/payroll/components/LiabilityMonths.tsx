import { CalendarClockIcon, LayoutGridIcon, ListIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { monthLabel } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import type { ViewToggleOption } from '@erp/components/PageKit';
import { sumMonths, type LiabilityMonth, type MonthState } from '../lib/liabilities';

type MonthsView = 'cards' | 'table';
export const MONTHS_VIEWS: readonly MonthsView[] = ['cards', 'table'];
export const MONTHS_VIEW_OPTIONS: readonly ViewToggleOption<MonthsView>[] = [
  { value: 'cards', label: 'Month cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Month table', icon: ListIcon },
];

const STATE_LABEL: Readonly<Record<MonthState, string>> = {
  open: 'Open',
  settled: 'Settled',
  quiet: '—',
  unknown: 'Balance unavailable',
};
const STATE_INK: Readonly<Record<MonthState, string>> = {
  open: 'text-warn',
  settled: 'text-good',
  quiet: 'text-ink3',
  unknown: 'text-ink3',
};

interface MonthsProps {
  readonly year: number;
  readonly rows: readonly LiabilityMonth[];
  /** The picked `YYYY-MM`, or '' for the whole year. */
  readonly selected: string;
  /** A month to narrow the lists below to, or null for the whole year. */
  readonly onSelect: (month: string | null) => void;
  readonly money: (value: number) => string;
}

function MonthCards({ year, rows, selected, onSelect, money }: MonthsProps) {
  return (
    <ol
      aria-label={`Payroll liabilities by month, ${year}`}
      className="grid grid-cols-2 gap-[var(--erp-gap,0.5rem)] sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6"
    >
      {rows.map(({ month, added, remitted, stillOwed, state }) => {
        const active = selected === month;
        return (
          <li key={month}>
            <button
              tabIndex={0}
              type="button"
              aria-pressed={active}
              onClick={() => onSelect(active ? null : month)}
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'flex w-full flex-col gap-0.5 border border-s-[3px] px-2 py-1.5 text-start transition-colors motion-reduce:transition-none',
                state === 'open' && 'border-s-warn bg-warnbg/40',
                state === 'settled' && 'border-s-good',
                state === 'quiet' && 'border-s-edge opacity-70',
                active
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                  : 'border-edge hover:bg-panel2',
              )}
            >
              <span className="flex items-center gap-1.5">
                <span className={cn(chromeText.sm, 'flex-1 font-semibold text-ink')}>
                  {monthLabel(month, 'axis')}
                </span>
                <span className={cn(chromeText.xs, 'font-medium', STATE_INK[state])}>
                  {STATE_LABEL[state]}
                </span>
              </span>
              <span className={cn(chromeText.xs, 'flex justify-between gap-2 text-ink3')}>
                Added <span className="erp-num text-ink2">{money(added)}</span>
              </span>
              <span className={cn(chromeText.xs, 'flex justify-between gap-2 text-ink3')}>
                Remitted <span className="erp-num text-ink2">{money(remitted)}</span>
              </span>
              {stillOwed > 0 && (
                <span className={cn(chromeText.xs, 'flex justify-between gap-2 text-warn')}>
                  Still owed <span className="erp-num font-semibold">{money(stillOwed)}</span>
                </span>
              )}
            </button>
          </li>
        );
      })}
    </ol>
  );
}

function MonthTable({ year, rows, selected, onSelect, money }: MonthsProps) {
  const columns: DataTableColumn<LiabilityMonth>[] = [
    {
      key: 'month',
      header: 'Month',
      render: (row) => (
        <span className="inline-flex items-center gap-1.5 font-medium text-ink">
          {monthLabel(row.month, 'long')}
          {row.month === selected && (
            <span className="rounded-full bg-[var(--eh-soft)] px-1.5 text-[12px] leading-4 font-semibold text-[var(--eh-ink)]">
              Selected
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'state',
      header: 'State',
      render: (row) => (
        <span className={cn('font-medium', STATE_INK[row.state])}>{STATE_LABEL[row.state]}</span>
      ),
    },
    { key: 'added', header: 'Added', align: 'right', render: (row) => money(row.added) },
    { key: 'remitted', header: 'Remitted', align: 'right', render: (row) => money(row.remitted) },
    {
      key: 'still',
      header: 'Still owed',
      align: 'right',
      render: (row) =>
        row.stillOwed > 0 ? (
          <span className="font-semibold text-warn">{money(row.stillOwed)}</span>
        ) : (
          '—'
        ),
    },
  ];
  const totals = sumMonths(rows);
  return (
    <DataTable
      label={`Payroll liabilities by month, ${year}`}
      columns={columns}
      rows={rows}
      rowKey={(row) => row.month}
      activeKey={selected || null}
      onRowActivate={(row) => onSelect(selected === row.month ? null : row.month)}
      empty={{ icon: <CalendarClockIcon />, title: 'No months' }}
      footer={
        <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
          <th scope="row" className="text-start font-semibold">
            {rows.length === 12 ? year : 'Shown months'}
          </th>
          <td />
          <td className="erp-num">{money(totals.added)}</td>
          <td className="erp-num">{money(totals.remitted)}</td>
          <td className="erp-num">
            {rows.some((row) => row.state === 'unknown') ? '—' : money(totals.stillOwed)}
          </td>
        </tr>
      }
    />
  );
}

/** A year of liability months, as cards or as a table; picking one narrows the lists below. */
export function LiabilityMonths({ view, ...props }: MonthsProps & { readonly view: MonthsView }) {
  return view === 'table' ? <MonthTable {...props} /> : <MonthCards {...props} />;
}
