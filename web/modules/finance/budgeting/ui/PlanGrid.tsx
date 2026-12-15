import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { GridCell, GridRow, MonthColumn, MonthlyActuals } from '../lib/budgetGrid';
import { accountLedgerPath, budgetingPath } from '../lib/presentation';
import { YEAR_KEY } from '../lib/usePlanWriter';
import { AmountCell } from './AmountCell';

const STICKY_COL = 'sticky start-0 z-[1] px-[var(--erp-cell-x,0.75rem)] text-start';

function lockedHint(cell: GridCell | undefined): string | undefined {
  if (cell?.multiple) return 'Several lines cover this month: change them on the lines screen.';
  const status = cell?.line?.status;
  if (!status || status === 'draft') return undefined;
  return `${status === 'locked' ? 'Locked' : 'Approved'} line`;
}

/** What was posted, under a month's amount; spending past the plan reads as bad. */
function Posted({
  value,
  over,
  format,
}: {
  readonly value: number;
  readonly over: boolean;
  readonly format: (value: number) => string;
}) {
  return (
    <span className={cn(chromeText.tight, 'erp-num block px-1.5', over ? 'text-bad' : 'text-ink3')}>
      <span className="sr-only">Posted </span>
      {format(value)}
    </span>
  );
}

/**
 * The plan as accounts by months: each month is an editable amount, "Year"
 * spreads a total evenly when every month is open (read only while any of
 * the row's months saves, so a spread never writes a month a second time),
 * and the footer adds up the shown accounts. With `actuals`, each started
 * month also shows what was posted.
 */
export function PlanGrid({
  year,
  months,
  rows,
  currentMonth,
  accountLabel,
  spendsAgainstBudget,
  money,
  compactMoney,
  editableFor,
  canSpread,
  isSaving,
  onCommit,
  onSpread,
  actuals,
  decimals,
}: {
  readonly year: number;
  readonly months: readonly MonthColumn[];
  readonly rows: readonly GridRow[];
  readonly currentMonth: string;
  readonly accountLabel: (accountId: string) => string;
  /** Posting more than planned on this account is overspending (not revenue). */
  readonly spendsAgainstBudget: (accountId: string) => boolean;
  readonly money: (value: number) => string;
  readonly compactMoney: (value: number) => string;
  readonly editableFor: (cell: GridCell | undefined) => boolean;
  readonly canSpread: boolean;
  readonly isSaving: (accountId: string, monthKey: string) => boolean;
  readonly onCommit: (row: GridRow, month: MonthColumn, amount: number) => void;
  readonly onSpread: (row: GridRow, yearly: number) => void;
  readonly actuals: MonthlyActuals | null;
  /** The budget currency's decimals: typed amounts are saved at them. */
  readonly decimals?: number | undefined;
}) {
  const monthTotal = (key: string) => rows.reduce((s, r) => s + (r.cells[key]?.amount ?? 0), 0);
  const postedTotal = (key: string) => {
    const month = actuals?.[key];
    return month ? rows.reduce((s, r) => s + (month[r.accountId] ?? 0), 0) : undefined;
  };
  const otherTotal = rows.reduce((s, r) => s + r.other, 0);
  const yearTotal = rows.reduce((s, r) => s + r.total, 0);

  return (
    <div className="overflow-x-auto print:overflow-visible">
      <table
        className="w-full min-w-[64rem] border-collapse print:min-w-0"
        aria-label={`Budget plan for ${year}`}
      >
        <thead>
          <tr className={cn(chromeText.xs, 'border-b border-edge text-ink3')}>
            <th scope="col" className={cn(STICKY_COL, 'bg-panel py-1.5 font-medium')}>
              Account
            </th>
            {months.map((m) => (
              <th
                key={m.key}
                scope="col"
                className={cn(
                  'erp-num px-2 py-1.5 font-medium',
                  m.key === currentMonth && 'text-[var(--eh-ink)]',
                )}
              >
                {m.label}
              </th>
            ))}
            <th scope="col" className="erp-num px-2 py-1.5 font-medium">
              Other
            </th>
            <th scope="col" className="erp-num px-2 py-1.5 font-medium">
              Year
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => {
            const label = accountLabel(row.accountId);
            const spends = spendsAgainstBudget(row.accountId);
            const spreadable = canSpread && months.every((m) => editableFor(row.cells[m.key]));
            return (
              <tr
                key={row.accountId}
                className={cn(
                  chromeText.sm,
                  'border-b border-edge last:border-0 hover:bg-panel2/60',
                )}
              >
                <th
                  scope="row"
                  className={cn(STICKY_COL, 'max-w-56 truncate bg-panel py-1 font-medium text-ink')}
                >
                  <Link
                    to={accountLedgerPath(row.accountId, `${year}-01-01`, `${year}-12-31`)}
                    className={cn(focusRing, 'rounded hover:underline')}
                  >
                    {label}
                  </Link>
                </th>
                {months.map((m) => {
                  const cell = row.cells[m.key];
                  const posted = actuals?.[m.key]?.[row.accountId];
                  return (
                    <td key={m.key} className="px-0.5 py-0.5 align-top" title={lockedHint(cell)}>
                      <AmountCell
                        value={cell?.amount ?? 0}
                        label={`${label}, ${m.label} ${year}`}
                        disabled={!editableFor(cell)}
                        saving={isSaving(row.accountId, m.key)}
                        decimals={decimals}
                        onCommit={(amount) => onCommit(row, m, amount)}
                      />
                      {posted !== undefined && Math.abs(posted) >= 0.005 && (
                        <Posted
                          value={posted}
                          over={spends && posted - (cell?.amount ?? 0) > 0.005}
                          format={compactMoney}
                        />
                      )}
                    </td>
                  );
                })}
                <td className="erp-num px-2 py-1 align-top text-ink3">
                  {row.other ? (
                    <Link
                      to={budgetingPath('lines', `q=${encodeURIComponent(label)}`)}
                      className={cn(focusRing, 'rounded hover:underline')}
                    >
                      {money(row.other)}
                    </Link>
                  ) : (
                    '—'
                  )}
                </td>
                <td className="px-0.5 py-0.5 align-top font-semibold">
                  {spreadable ? (
                    <AmountCell
                      value={row.total}
                      label={`${label}, whole year (spread evenly)`}
                      disabled={false}
                      saving={
                        isSaving(row.accountId, YEAR_KEY) ||
                        months.some((m) => isSaving(row.accountId, m.key))
                      }
                      decimals={decimals}
                      onCommit={(amount) => onSpread(row, amount)}
                    />
                  ) : (
                    <span className="erp-num block px-1.5 py-1">{money(row.total)}</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
        <tfoot>
          <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2 font-semibold')}>
            <th scope="row" className={cn(STICKY_COL, 'bg-panel2 py-1.5')}>
              Total
            </th>
            {months.map((m) => {
              const posted = postedTotal(m.key);
              return (
                <td key={m.key} className="erp-num px-2 py-1.5 align-top">
                  {compactMoney(monthTotal(m.key))}
                  {posted !== undefined && (
                    <span className={cn(chromeText.tight, 'block font-normal text-ink3')}>
                      <span className="sr-only">Posted </span>
                      {compactMoney(posted)}
                    </span>
                  )}
                </td>
              );
            })}
            <td className="erp-num px-2 py-1.5 align-top">{compactMoney(otherTotal)}</td>
            <td className="erp-num px-2 py-1.5 align-top">{money(yearTotal)}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}
