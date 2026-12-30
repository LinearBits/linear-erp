import { useState } from 'react';
import { matchTerms } from '@erp/kit/termSearch';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { SearchField } from '@erp/components/HubParts';
import { ToolbarSelect } from './ToolbarSelect';
import { Link } from 'react-router-dom';
import type { ErpRecord } from '@erp/kit/entity';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { numberOf } from '../lib/fields';
import { budgetingPath, budgetStatus } from '../lib/presentation';

/** Budgets with their year, status, and total, each opening in the planner. */
export function BudgetList({
  budgets,
  money,
}: {
  readonly budgets: readonly ErpRecord[];
  readonly money: (value: number) => string;
}) {
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('');
  const matches = matchTerms(query);
  const shown = budgets.filter((budget) =>
    matches(
      String(budget.name ?? ''),
      String(budget.fiscal_year ?? ''),
      budgetStatus(budget.status).label,
    ),
  );
  if (sort === 'name')
    shown.sort((a, b) => String(a.name ?? '').localeCompare(String(b.name ?? '')));
  if (sort === 'year') shown.sort((a, b) => numberOf(b.fiscal_year) - numberOf(a.fiscal_year));
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 p-2">
        <SearchField
          label="Search listed budgets"
          value={query}
          onChange={setQuery}
          placeholder="Budget, year or status"
        />
        <ToolbarSelect label="Order budgets" value={sort} onChange={setSort}>
          <option value="">Original order</option>
          <option value="name">Name</option>
          <option value="year">Newest fiscal year</option>
        </ToolbarSelect>
        <ReportCsvButton
          title="Listed budgets"
          accessibleLabel="Export listed budgets"
          disabled={!shown.length}
          header={['Budget', 'Fiscal year', 'Status', 'Total']}
          rows={() =>
            shown.map((b) => [
              String(b.name ?? ''),
              String(b.fiscal_year ?? ''),
              budgetStatus(b.status).label,
              b.total_amount == null ? '' : money(numberOf(b.total_amount)),
            ])
          }
        />
      </div>
      {!shown.length && (
        <p role="status" className="p-2 text-ink3">
          No listed budgets match this search.
        </p>
      )}
      <ul className="flex flex-col">
        {shown.map((b) => {
          const status = budgetStatus(b['status']);
          return (
            <li key={String(b.id)} className="border-b border-edge last:border-0">
              <Link
                to={budgetingPath('planner', `budget=${encodeURIComponent(String(b.id))}`)}
                className={cn(
                  focusRing,
                  chromeText.sm,
                  'flex min-h-8 flex-wrap items-center gap-x-2 gap-y-1 px-[var(--erp-panel-pad,0.75rem)] py-1.5 hover:bg-panel2 sm:flex-nowrap',
                )}
              >
                <span className="min-w-0 grow basis-full truncate font-medium text-ink sm:basis-0">
                  {String(b['name'] ?? '') || 'Budget'}
                </span>
                <span className="erp-num text-ink3">{String(b['fiscal_year'] ?? '')}</span>
                <Chip tone={status.tone}>{status.label}</Chip>
                <span className="erp-num ms-auto shrink-0 text-ink sm:w-28">
                  {money(numberOf(b['total_amount']))}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </>
  );
}
