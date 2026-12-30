import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { formatPercent } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import type { CostCenterFigures, CostCenterLine, SplitLine } from '../lib/costCenters';
import { recordPath } from '../lib/links';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const KIND_LABELS: Readonly<Record<string, string>> = {
  branch: 'Branch',
  department: 'Department',
  project: 'Project',
};

const amountClass = (value: number) => cn(CELL, 'erp-num', value < 0 ? 'text-bad' : 'text-ink');

function Figures({
  figures,
  money,
}: {
  readonly figures: CostCenterFigures;
  readonly money: (value: number) => string;
}) {
  return (
    <>
      <td className={cn(CELL, 'erp-num')}>{money(figures.revenue)}</td>
      <td className={cn(CELL, 'erp-num')}>{money(figures.costOfSales)}</td>
      <td className={cn(CELL, 'erp-num')}>{money(figures.expenses)}</td>
      <td className={cn(amountClass(figures.profit), 'font-medium')}>{money(figures.profit)}</td>
    </>
  );
}

/** Each cost center's income, costs and profit, then the unassigned and the company's. */
export function CostCenterTable({
  lines,
  unassigned,
  directOnly,
  total,
  money,
}: {
  readonly lines: readonly CostCenterLine[];
  readonly unassigned: CostCenterFigures;
  readonly directOnly: boolean;
  readonly total: CostCenterFigures;
  readonly money: (value: number) => string;
}) {
  const budgeted = lines.some((line) => line.budget > 0);
  return (
    <div className="overflow-x-auto">
      <table aria-label="Profit by cost center" className="w-full min-w-[44rem]">
        <thead>
          <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
            <th scope="col" className={HEAD_CELL}>
              Cost center
            </th>
            <th scope="col" className={NUM_HEAD}>
              Income
            </th>
            <th scope="col" className={NUM_HEAD}>
              Cost of sales
            </th>
            <th scope="col" className={NUM_HEAD}>
              Expenses
            </th>
            <th scope="col" className={NUM_HEAD}>
              Profit
            </th>
            {budgeted && (
              <th scope="col" className={cn(HEAD_CELL, 'w-44')}>
                Expenses against annual budget
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {lines.map((line) => {
            const figures = directOnly ? line.own : line.total;
            const budget = directOnly ? line.ownBudget : line.budget;
            const used = budget > 0 ? figures.expenses / budget : null;
            return (
              <tr
                key={line.id}
                className={cn(chromeText.sm, 'border-b border-edge', !line.active && 'opacity-60')}
              >
                <th
                  scope="row"
                  className={cn(CELL, 'pe-2 text-start font-normal')}
                  style={{ paddingInlineStart: `${0.75 + line.depth * 1.1}rem` }}
                >
                  <Link
                    to={recordPath('finance', 'cost-centers', line.id)}
                    className={cn(focusRing, 'rounded hover:underline')}
                  >
                    <span className={cn(chromeText.xs, 'me-1.5 font-mono text-ink3')}>
                      {line.code}
                    </span>
                    <span className="font-medium text-ink">{line.name}</span>
                  </Link>
                  <Chip tone="muted" className="ms-1.5">
                    {line.active ? (KIND_LABELS[line.kind] ?? line.kind) : 'Inactive'}
                  </Chip>
                  {!directOnly && line.hasParts && line.own.profit !== line.total.profit && (
                    <span className={cn(chromeText.tight, 'block text-ink3')}>
                      {money(line.own.profit)} profit of its own
                    </span>
                  )}
                </th>
                <Figures figures={figures} money={money} />
                {budgeted && (
                  <td className={CELL}>
                    {used === null ? (
                      <span className={cn(chromeText.xs, 'text-ink3')}>No budget</span>
                    ) : (
                      <span className="flex flex-col gap-0.5">
                        <Meter
                          value={Math.max(0, Math.min(used, 1))}
                          max={1}
                          tone={used > 1 ? 'bad' : used > 0.9 ? 'warn' : 'accent'}
                          height={5}
                          label={`${line.name}: ${formatPercent(used * 100, 0)} of ${money(budget)}`}
                        />
                        <span
                          className={cn(
                            chromeText.tight,
                            'tabular-nums',
                            used > 1 ? 'text-bad' : 'text-ink3',
                          )}
                        >
                          {formatPercent(used * 100, 0)} of {money(budget)}
                        </span>
                      </span>
                    )}
                  </td>
                )}
              </tr>
            );
          })}
          <tr className={cn(chromeText.sm, 'border-b border-edge')}>
            <th scope="row" className={cn(CELL, 'text-start font-medium text-ink2')}>
              Unassigned
            </th>
            <Figures figures={unassigned} money={money} />
            {budgeted && <td />}
          </tr>
        </tbody>
        <tfoot>
          <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2 font-semibold')}>
            <th scope="row" className={cn(CELL, 'text-start text-ink')}>
              Company
            </th>
            <Figures figures={total} money={money} />
            {budgeted && <td />}
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

/** A whole statement with an amount per column: cost centers or companies. */
export function StatementColumns({
  title = 'Statement',
  description,
  label,
  actions,
  headers,
  lines,
  money,
}: {
  readonly title?: string | undefined;
  readonly description: string;
  /** Names the table for a screen reader. */
  readonly label: string;
  readonly actions?: ReactNode;
  readonly headers: readonly string[];
  readonly lines: readonly SplitLine[];
  readonly money: (value: number) => string;
}) {
  return (
    <ErpSection title={title} description={description} actions={actions} landmark>
      <div className="overflow-x-auto">
        <table
          aria-label={label}
          className="w-full"
          style={{ minWidth: `${14 + headers.length * 8}rem` }}
        >
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={cn(HEAD_CELL, 'sticky start-0 bg-panel')}>
                Line
              </th>
              {headers.map((header, i) => (
                <th key={`${header}-${i}`} scope="col" className={NUM_HEAD}>
                  {header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lines.map((line) => {
              const strong = line.kind === 'total' || line.kind === 'subtotal';
              return (
                <tr
                  key={line.key}
                  className={cn(chromeText.sm, 'border-b border-edge last:border-0')}
                >
                  <th
                    scope="row"
                    className={cn(
                      CELL,
                      'sticky start-0 bg-panel text-start',
                      strong || line.kind === 'heading'
                        ? 'font-medium text-ink'
                        : 'ps-5 font-normal text-ink2',
                    )}
                  >
                    {line.label}
                  </th>
                  {line.amounts.map((amount, i) => (
                    <td
                      key={i}
                      className={cn(amountClass(amount ?? 0), strong ? 'font-medium' : undefined)}
                    >
                      {amount === null ? null : money(amount)}
                    </td>
                  ))}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </ErpSection>
  );
}
