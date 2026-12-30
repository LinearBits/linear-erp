import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { Monogram } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import {
  BOARD_FIGURES,
  BOARD_SORTS,
  boardTotals,
  effectiveRate,
  sortLeaderboard,
  type BoardFigure,
  type SellerRow,
} from '../lib/leaderboard';

type Money = (value: number) => string;

interface BoardProps {
  readonly rows: readonly SellerRow[];
  readonly names: ReadonlyMap<string, string>;
  readonly money: Money;
}

interface LeaderboardProps extends BoardProps {
  /** Shows each person's pending, approved, and paid split. */
  readonly payout: boolean;
}

/** The ranked list shows the top of the board; the table lists everyone. */
export const RANKED_LIMIT = 12;

const employeePath = (employeeId: string) =>
  `${erpModulePath('hr', 'employees')}?record=${encodeURIComponent(employeeId)}`;

const entriesPath = (employeeId: string) =>
  `${erpModulePath('commissions', 'entries')}?f.employee_id=${encodeURIComponent(employeeId)}&status=all`;

const nameOf = (names: ReadonlyMap<string, string>, employeeId: string) =>
  names.get(employeeId) ?? 'Employee';

/** Top earners as ranked rows: net figure, payout mix, and a bar against the leader. */
export function RankedLeaderboard({ rows, names, money, payout }: LeaderboardProps) {
  const top = Math.max(1, ...rows.map((row) => Math.abs(row.net)));
  return (
    <ol aria-label="Employees by net commission" className="m-0 flex list-none flex-col p-0">
      {rows.slice(0, RANKED_LIMIT).map((row, index) => {
        const name = nameOf(names, row.employeeId);
        const rate = effectiveRate(row);
        return (
          <li key={row.employeeId} className="flex flex-wrap items-center gap-1">
            <Link
              to={employeePath(row.employeeId)}
              className={cn(
                focusRing,
                'flex min-h-8 min-w-0 flex-1 items-center gap-2.5 rounded px-1.5 py-[var(--erp-cell-y,0.4rem)] hover:bg-panel2',
              )}
            >
              <span className={cn(chromeText.xs, 'erp-num w-4 text-ink3')}>
                {formatCount(index + 1)}
              </span>
              <Monogram name={name} size="sm" />
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate text-ink')}>{name}</span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {[
                    countOf(row.sales, 'sale'),
                    rate !== null ? `${formatPercent(rate)} of ${money(row.base)}` : '',
                    row.clawedBack > 0 ? `−${money(row.clawedBack)} clawed back` : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              <span className="flex w-32 shrink-0 flex-col items-end gap-1">
                <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                  {money(row.net)}
                </span>
                {payout && (
                  <StatusMix
                    className="w-full"
                    legend={false}
                    label={`${name}: paid, approved, pending`}
                    parts={[
                      { key: 'paid', label: 'Paid', count: Math.max(0, row.paid), tone: 'good' },
                      {
                        key: 'approved',
                        label: 'Approved',
                        count: Math.max(0, row.approved),
                        tone: 'accent',
                      },
                      {
                        key: 'pending',
                        label: 'Pending',
                        count: Math.max(0, row.pending),
                        tone: 'warn',
                      },
                    ]}
                  />
                )}
                <span
                  aria-hidden="true"
                  className="h-0.5 self-end rounded-full bg-[var(--eh)]"
                  style={{ width: `${Math.max(4, (Math.abs(row.net) / top) * 100)}%` }}
                />
              </span>
            </Link>
            <Link
              to={entriesPath(row.employeeId)}
              aria-label={`Commission entries for ${name}`}
              className={cn(focusRing, chromeText.xs, 'rounded p-1 text-ink2 hover:underline')}
            >
              Entries
            </Link>
          </li>
        );
      })}
    </ol>
  );
}

const FIGURE_COLUMNS: readonly {
  readonly key: BoardFigure;
  readonly label: string;
  readonly strong?: boolean;
  /** One of the payout-status columns the "Payout status" switch hides. */
  readonly payout?: boolean;
}[] = [
  { key: 'earned', label: 'Earned' },
  { key: 'clawedBack', label: 'Clawed back' },
  { key: 'adjusted', label: 'Adjusted' },
  { key: 'net', label: 'Net', strong: true },
  { key: 'pending', label: 'Pending', payout: true },
  { key: 'approved', label: 'Approved', payout: true },
  { key: 'paid', label: 'Paid', payout: true },
];

const figureTone = (figure: number, strong: boolean | undefined) =>
  figure === 0 ? 'text-ink3' : strong ? 'font-semibold text-ink' : 'text-ink2';

/**
 * Every employee's commission broken down: sales, rate, earned to net, and
 * payout status, sortable by any column, with everyone's total underneath.
 */
export function LeaderboardTable({ rows, names, money, payout }: LeaderboardProps) {
  const navigate = useNavigate();
  const [storedSort, setSort] = useScreenPref<string>('leaderboard:sort', '-net', {
    allowed: BOARD_SORTS,
  });
  const figures = payout ? FIGURE_COLUMNS : FIGURE_COLUMNS.filter((column) => !column.payout);
  const sortedBy = storedSort.replace(/^-/, '');
  const sortHidden = FIGURE_COLUMNS.some(
    (column) => column.key === sortedBy && !figures.includes(column),
  );
  const sort = sortHidden ? '-net' : storedSort;
  const sorted = useMemo(
    () => sortLeaderboard(rows, sort, (id) => nameOf(names, id)),
    [rows, sort, names],
  );
  const total = useMemo(() => boardTotals(rows), [rows]);
  const totalRate = effectiveRate(total);
  const columns: readonly DataTableColumn<SellerRow>[] = [
    {
      key: 'employee',
      header: 'Employee',
      sortable: true,
      render: (row) => (
        <span className="flex flex-col items-start gap-0.5">
          <Link
            to={employeePath(row.employeeId)}
            className={cn(focusRing, 'rounded text-ink hover:underline')}
          >
            {nameOf(names, row.employeeId)}
          </Link>
          <Link
            to={entriesPath(row.employeeId)}
            aria-label={`Commission entries for ${nameOf(names, row.employeeId)}`}
            className={cn(focusRing, chromeText.xs, 'rounded text-ink2 hover:underline')}
          >
            Entries
          </Link>
        </span>
      ),
    },
    {
      key: 'sales',
      header: 'Sales',
      align: 'right',
      sortable: true,
      render: (row) => <span className="erp-num">{formatCount(row.sales)}</span>,
    },
    {
      key: 'rate',
      header: 'Rate',
      align: 'right',
      sortable: true,
      render: (row) => {
        const rate = effectiveRate(row);
        return <span className="erp-num">{rate === null ? '—' : formatPercent(rate)}</span>;
      },
    },
    ...figures.map((column): DataTableColumn<SellerRow> => ({
      key: column.key,
      header: column.label,
      align: 'right',
      sortable: true,
      render: (row) => {
        const figure = BOARD_FIGURES[column.key](row);
        return (
          <span className={cn('erp-num', figureTone(figure, column.strong))}>
            {figure === 0 ? '—' : money(figure)}
          </span>
        );
      },
    })),
  ];
  return (
    <DataTable
      label="Commission by employee"
      columns={columns}
      rows={sorted}
      rowKey={(row) => row.employeeId}
      sort={sort}
      onSort={(next) => setSort(next ?? '-net')}
      onRowActivate={(row) => void navigate(employeePath(row.employeeId))}
      empty={{ title: 'No commission in this window' }}
      footer={
        rows.length > 1 ? (
          <tr>
            <th scope="row" className="text-start font-semibold">
              Total
            </th>
            <td className="erp-num">{formatCount(total.sales)}</td>
            <td className="erp-num">{totalRate === null ? '—' : formatPercent(totalRate)}</td>
            {figures.map((column) => {
              const figure = BOARD_FIGURES[column.key](total);
              return (
                <td key={column.key} className={cn('erp-num', column.strong && 'font-semibold')}>
                  {figure === 0 ? '—' : money(figure)}
                </td>
              );
            })}
          </tr>
        ) : undefined
      }
    />
  );
}

/**
 * Approved, unpaid commission per employee. A negative balance is not a
 * payment: it is said as what comes off the employee's next payout.
 */
export function OwedList({
  rows,
  names,
  money,
  mayPay,
  onPayOut,
}: BoardProps & {
  readonly mayPay: (employeeId: string) => boolean;
  readonly onPayOut: (employeeId: string) => void;
}) {
  return (
    <ul aria-label="Approved commission by employee" className="m-0 flex list-none flex-col p-0">
      {rows.map((row) => {
        const name = nameOf(names, row.employeeId);
        const owes = row.approved < 0;
        return (
          <li
            key={row.employeeId}
            className="flex items-center gap-2.5 px-1.5 py-[var(--erp-cell-y,0.4rem)]"
          >
            <Monogram name={name} size="sm" />
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>{name}</span>
            <span
              className={cn(chromeText.sm, 'erp-num', owes ? 'text-ink3' : 'font-medium text-ink')}
            >
              {owes ? `${money(-row.approved)} off next payout` : money(row.approved)}
            </span>
            {mayPay(row.employeeId) && (
              <Btn
                size="xs"
                variant="ghost"
                aria-label={`Pay out ${name}`}
                onClick={() => onPayOut(row.employeeId)}
              >
                Pay out
              </Btn>
            )}
          </li>
        );
      })}
    </ul>
  );
}
