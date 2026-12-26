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
  return (
    <ul className="flex flex-col">
      {budgets.map((b) => {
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
  );
}
