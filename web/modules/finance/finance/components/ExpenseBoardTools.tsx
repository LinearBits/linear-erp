import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ErpToolbar } from '@erp/components/PageKit';
import { showingOf } from '@erp/kit/format';
import { EXPENSE_STAGES } from './expenseStages';
import type { ParamPatch } from './useUrlParams';

export function ExpenseBoardTools({
  search,
  stage,
  count,
  total,
  setParam,
  firstPending,
}: {
  readonly search: string;
  readonly stage: string;
  readonly count: number;
  readonly total: number;
  readonly setParam: ParamPatch;
  readonly firstPending: string | undefined;
}) {
  return (
    <ErpToolbar
      label="Find expenses"
      start={
        <>
          <SearchField
            label="Search expenses"
            placeholder="Description, category or reason"
            value={search}
            onChange={(q) => setParam({ q })}
            onClear={() => setParam({ q: '' })}
            className="w-64 max-w-full"
          />
          <select
            aria-label="Expense stage"
            className={cn(INPUT_CLS, 'w-auto max-w-full')}
            value={stage}
            onChange={(e) => setParam({ stage: e.target.value })}
          >
            <option value="">All stages</option>
            {EXPENSE_STAGES.map((column) => (
              <option key={column.id} value={column.id}>
                {column.title}
              </option>
            ))}
          </select>
          {(search || stage) && (
            <>
              <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
                {count ? showingOf(count, total, 'expense') : 'No matching expenses'}
              </span>
              <Btn variant="quiet" onClick={() => setParam({ q: '', stage: '' })}>
                Clear filters
              </Btn>
            </>
          )}
        </>
      }
      end={
        firstPending && (
          <Btn variant="quiet" onClick={() => setParam({ expense: firstPending })}>
            Review pending expenses
          </Btn>
        )
      }
    />
  );
}
