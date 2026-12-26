import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { DataTableColumn } from '@erp/components/DataTable';
import type { ErpBoardColumn } from '@erp/components/ErpBoard';
import type { ExpenseRow } from '../lib/expenses';
import { expenseCategoryLabel as categoryLabel } from '../lib/paymentOptions';

/** The approval stages an expense moves through, in board order. */
export const EXPENSE_STAGES: readonly ErpBoardColumn[] = [
  { id: 'draft', title: 'Draft' },
  { id: 'pending', title: 'Waiting for approval', tone: 'warn' },
  { id: 'approved', title: 'Approved, unpaid', tone: 'accent' },
  { id: 'paid', title: 'Paid', tone: 'good' },
  { id: 'rejected', title: 'Rejected', tone: 'bad' },
];

const STAGE_CHIP: Readonly<Record<string, 'warn' | 'accent' | 'good' | 'bad'>> = {
  pending: 'warn',
  approved: 'accent',
  paid: 'good',
  rejected: 'bad',
};

export const stageLabel = (status: string) =>
  EXPENSE_STAGES.find((c) => c.id === status)?.title ?? status;

/** The approval board's expenses as table columns; the description opens the expense. */
export function expenseListColumns({
  money,
  onOpen,
}: {
  readonly money: (value: number) => string;
  readonly onOpen: (id: string) => void;
}): DataTableColumn<ExpenseRow>[] {
  return [
    {
      key: 'description',
      header: 'Expense',
      sortable: true,
      render: (e) => (
        <span className="flex min-w-0 flex-col leading-tight">
          <button
            tabIndex={0}
            type="button"
            onClick={() => onOpen(e.id)}
            className={cn(
              focusRing,
              'truncate rounded text-start font-medium text-ink hover:underline',
            )}
          >
            {e.description || categoryLabel(e.category)}
          </button>
          {e.status === 'rejected' && e.rejectionReason && (
            <span className={cn(chromeText.tight, 'truncate text-bad')}>{e.rejectionReason}</span>
          )}
        </span>
      ),
    },
    {
      key: 'category',
      header: 'Category',
      sortable: true,
      render: (e) => categoryLabel(e.category),
    },
    {
      key: 'date',
      header: 'Date',
      sortable: true,
      render: (e) => dayMediumLabel(e.date) || 'No date',
    },
    {
      key: 'stage',
      header: 'Stage',
      sortable: true,
      render: (e) => (
        <Chip tone={STAGE_CHIP[e.status] ?? 'default'} icon={null}>
          {stageLabel(e.status)}
        </Chip>
      ),
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      sortable: true,
      render: (e) => <span className="font-semibold text-ink">{money(e.amount)}</span>,
    },
  ];
}

/** An expense on the approval board: what it is, when, how much, and why it was rejected. */
export function ExpenseCard({
  expense: e,
  money,
  onOpen,
}: {
  readonly expense: ExpenseRow;
  readonly money: (value: number) => string;
  readonly onOpen: (id: string) => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      onClick={() => onOpen(e.id)}
      className={cn(focusRing, 'flex w-full flex-col gap-0.5 rounded text-start')}
    >
      <span className={cn(chromeText.sm, 'line-clamp-2 font-medium text-ink')}>
        {e.description || categoryLabel(e.category)}
      </span>
      <span className={cn(chromeText.xs, 'flex items-center justify-between gap-2 text-ink3')}>
        <span className="truncate">
          {categoryLabel(e.category)} · {dayMediumLabel(e.date) || 'No date'}
        </span>
        <span className="erp-num font-semibold text-ink">{money(e.amount)}</span>
      </span>
      {e.status === 'rejected' && e.rejectionReason && (
        <span className={cn(chromeText.tight, 'line-clamp-2 text-bad')}>{e.rejectionReason}</span>
      )}
    </button>
  );
}
