import { useMemo, useRef, useState } from 'react';
import {
  BanknoteIcon,
  CheckCircle2Icon,
  ClockIcon,
  Columns3Icon,
  ListIcon,
  PieChartIcon,
  ReceiptTextIcon,
  WalletIcon,
  XCircleIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, useToast } from '@linearbits/sdk/ui';
import {
  countOf,
  currencyMinorUnits,
  formatCount,
  formatMoney,
  formatPercent,
  showingOf,
} from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { loadPendingApprovals } from '@erp/hooks/usePendingApprovals';
import { withPendingApproval } from '@erp/kit/pendingApprovals';
import { actionWhenFields, pendingApprovalOf } from '@erp/kit/actionRules';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpBoard } from '@erp/components/ErpBoard';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import {
  ErpSection,
  ErpStack,
  SplitView,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { expenseCategoryLabel as categoryLabel } from '../lib/paymentOptions';
import { budgetWarnings } from '../lib/budgetWarnings';
import { decideExpense } from '../lib/expenseDecision';
import { categoryTotals, expenseMove, readExpenses, type ExpenseRow } from '../lib/expenses';
import { expensesSurface } from '../surfaces/moneySurfaces';
import { financePath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import {
  DirectExpenseSheet,
  EXPENSE_INVALIDATES,
  type DirectExpenseMode,
} from '../components/DirectExpenseSheet';
import { ExpenseDetailSheet } from '../components/ExpenseDetailSheet';
import { ExpenseBoardTools } from '../components/ExpenseBoardTools';
import {
  EXPENSE_STAGES,
  ExpenseCard,
  expenseListColumns,
  stageLabel,
} from '../components/expenseStages';
import { Notice } from '../components/Notice';
import { RejectExpenseSheet } from '../components/RejectExpenseSheet';
import { PeriodControls } from '../components/PeriodControls';
import { usePeriodRange } from '../components/usePeriodRange';
import { useUrlParams } from '../components/useUrlParams';

const OPEN = new Set(['draft', 'pending', 'approved']);
/** A drag to Approved, Rejected or Paid runs that action: it carries the action's own rules. */
const DECISIONS: Readonly<Record<string, string>> = {
  approveExpense: 'approve',
  rejectExpense: 'reject',
  reimburseExpense: 'pay',
};
const RULE_FIELDS = actionWhenFields(expensesSurface.actions ?? []);
const STAGE_ORDER = new Map(EXPENSE_STAGES.map((stage, i) => [stage.id, i] as const));

function expenseSortValue(e: ExpenseRow, key: string): string | number | undefined {
  switch (key) {
    case 'description':
      return e.description || categoryLabel(e.category);
    case 'category':
      return categoryLabel(e.category);
    case 'date':
      return e.date;
    case 'stage':
      return STAGE_ORDER.get(e.status) ?? EXPENSE_STAGES.length;
    case 'amount':
      return e.amount;
    default:
      return undefined;
  }
}

type ExpenseView = 'board' | 'list';
const VIEW_MODES: readonly ExpenseView[] = ['board', 'list'];
const VIEW_OPTIONS: readonly ViewToggleOption<ExpenseView>[] = [
  { value: 'board', label: 'Board', icon: Columns3Icon },
  { value: 'list', label: 'List', icon: ListIcon },
];

/**
 * Expenses as an approval board (submit, approve, reject, pay by dragging a
 * card or its "Move to" menu), spend by category over a period, and each
 * expense's receipts.
 */
export default function ExpenseBoardPage() {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('this-month', 'off');
  const [params, setParam] = useUrlParams();
  const openId = params.get('expense') ?? '';
  const sort = params.get('sort') ?? undefined;
  const search = params.get('q') ?? '';
  const stage = params.get('stage') ?? '';
  const [rejecting, setRejecting] = useState<{
    item: ExpenseRow;
    approvalId?: string | undefined;
  } | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const moving = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [directMode, setDirectMode] = useState<DirectExpenseMode | null>(null);
  const [view, setView] = useViewMode<ExpenseView>(VIEW_MODES, 'board');
  const canRecordPaid = can('expense:approve');
  const canRecordPetty = can('cashmovement:create');

  const list = useErpResource<EntityPage>('entity:Expense:finance-board', (signal) =>
    listEntities('Expense', {
      sort: '-expense_date',
      size: 300,
      fields: [
        'description',
        'category',
        'amount',
        'expense_date',
        'status',
        'rejection_reason',
        ...RULE_FIELDS,
      ],
      signal,
    }),
  );
  const listed = useMemo(() => list.data?.items ?? [], [list.data]);
  const expenses = useMemo(() => readExpenses(listed), [listed]);
  const ids = useMemo(() => expenses.map((e) => e.id).sort(), [expenses]);
  const approvals = useErpResource(
    ids.length ? `entity:Expense:pending-approvals:expense:${ids.join(',')}` : null,
    (signal) => loadPendingApprovals('expense', ids, signal),
  );
  const isAvailable = useActionAvailable();
  const recordsById = useMemo(
    () =>
      new Map(
        listed.map((record) => [String(record['id']), withPendingApproval(record, approvals.data)]),
      ),
    [listed, approvals.data],
  );
  const stale =
    list.loading ||
    Boolean(list.error || list.lastError) ||
    approvals.loading ||
    Boolean(approvals.error || approvals.lastError) ||
    !approvals.data;
  const canMove = (item: ExpenseRow, to: string) => {
    const move = expenseMove(item.status, to);
    const record = recordsById.get(item.id);
    if (!move || !record || !expenses.includes(item) || busy || stale || !can(move.permission))
      return false;
    const action = expensesSurface.actions?.find((a) => a.id === DECISIONS[move.fn]);
    return !action || isAvailable(action, record);
  };
  const { from, to } = period.range;
  const inPeriod = (e: ExpenseRow) => e.date >= from && e.date <= to;
  const scoped = useMemo(
    () =>
      expenses.filter(
        (e) =>
          OPEN.has(e.status) ||
          ((e.status === 'paid' || e.status === 'rejected') && e.date >= from && e.date <= to),
      ),
    [expenses, from, to],
  );
  const boardItems = useMemo(() => {
    const term = search.trim().toLowerCase();
    return scoped.filter(
      (e) =>
        (!stage || e.status === stage) &&
        (!term ||
          [e.description, categoryLabel(e.category), e.rejectionReason].some((value) =>
            value.toLowerCase().includes(term),
          )),
    );
  }, [scoped, search, stage]);
  const listRows = useMemo(
    () => sortRowsBy(boardItems, sort, expenseSortValue),
    [boardItems, sort],
  );
  const readCount = list.data?.items.length ?? 0;
  const unread = Math.max(0, (list.data?.total ?? 0) - readCount);
  const partial = unread > 0 || list.data?.hasMore === true;
  const decimals = currencyMinorUnits(currency);
  const totals = useMemo(
    () => categoryTotals(expenses, from, to, decimals),
    [expenses, from, to, decimals],
  );
  const booked = totals.reduce((sum, t) => sum + t.amount, 0);
  const matching = (status: string, onlyPeriod: boolean) =>
    expenses.filter((e) => e.status === status && (!onlyPeriod || inPeriod(e)));
  const sumOf = (status: string, onlyPeriod = false) =>
    matching(status, onlyPeriod).reduce((s, e) => s + e.amount, 0);
  const countIn = (status: string, onlyPeriod = false) => matching(status, onlyPeriod).length;

  const columns = EXPENSE_STAGES.map((c) => ({
    ...c,
    meta: money(boardItems.filter((e) => e.status === c.id).reduce((s, e) => s + e.amount, 0)),
  }));

  /** Runs the move; false when it did not happen. */
  const runMove = async (item: ExpenseRow, to: string, why?: string): Promise<boolean> => {
    const move = expenseMove(item.status, to);
    if (!move || moving.current || !canMove(item, to) || (move.needsReason && !why?.trim()))
      return false;
    moving.current = true;
    setBusy(true);
    setError(null);
    try {
      let answer: unknown;
      if (move.fn === 'approveExpense' || move.fn === 'rejectExpense') {
        const record = recordsById.get(item.id);
        answer = await decideExpense(
          item.id,
          move.fn === 'approveExpense' ? 'approved' : 'rejected',
          why,
          record ? pendingApprovalOf(record) : null,
        );
      } else {
        answer = await callErpFunction(move.fn, {
          expense_id: item.id,
          ...(why ? { reason: why } : {}),
        });
      }
      for (const prefix of EXPENSE_INVALIDATES) invalidateErpResources(prefix);
      list.reload();
      approvals.reload();
      toast.push(move.done, 'success');
      for (const warning of budgetWarnings(answer)) toast.push(warning, 'warn');
      return true;
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The expense did not move.');
      return false;
    } finally {
      moving.current = false;
      setBusy(false);
    }
  };

  const onMove = (item: ExpenseRow, to: string) => {
    const move = expenseMove(item.status, to);
    if (!move || moving.current || !canMove(item, to)) return;
    if (move.needsReason) {
      setReason('');
      setError(null);
      setRejecting({ item, approvalId: approvals.data?.get(item.id)?.approvalId });
      return;
    }
    return runMove(item, to).then(() => undefined);
  };

  const opened = expenses.find((e) => e.id === openId);
  const setOpen = (id: string) => setParam({ expense: id });
  const pending = listRows.filter((e) => e.status === 'pending');
  const index = pending.findIndex((e) => e.id === openId);
  const rejectionChanged =
    rejecting &&
    (!expenses.includes(rejecting.item) ||
      rejecting.approvalId !== approvals.data?.get(rejecting.item.id)?.approvalId);
  const periodTitle = rangeTitle(from, to) || 'this period';
  const listColumns = expenseListColumns({ money, onOpen: setOpen });
  const cursor = useListCursor(listRows, (e) => e.id, {
    enabled: view === 'list',
    onOpen: (e) => setOpen(e.id),
  });

  return (
    <ErpPage
      icon={ReceiptTextIcon}
      eyebrow="Finance"
      title="Expense approvals"
      description="Move expenses from draft to paid, see where the money went by category, and check each expense's receipts."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'finance.expense_policy',
              title: 'Expense policy',
            }}
          >
            Expense policy flow
          </LogicFlowButton>
          {(canRecordPaid || canRecordPetty) && (
            <Btn
              size="sm"
              variant="quiet"
              icon={<BanknoteIcon className="size-3.5" />}
              onClick={() => setDirectMode(canRecordPaid ? 'paid' : 'petty')}
            >
              Direct paid / petty cash
            </Btn>
          )}
          {can('expense:create') && (
            <NewButton noun="expense" to={financePath('expenses', { new: '1' })} />
          )}
          <ButtonLink size="sm" variant="quiet" to={financePath('expenses')}>
            All expenses
          </ButtonLink>
          <RecordAutomationBar entity="Expense" />
          <RefreshButton
            loading={list.loading || approvals.loading}
            onClick={() => {
              list.reload();
              approvals.reload();
            }}
            updatedAt={list.updatedAt ?? null}
          />
        </>
      }
    >
      <ErpStack>
        <PeriodControls
          period={period}
          withCompare={false}
          end={
            <ViewToggle
              label="Show expenses as"
              options={VIEW_OPTIONS}
              value={view}
              onChange={setView}
            />
          }
        />

        {list.loading && !list.data ? (
          <KpiStripSkeleton count={4} />
        ) : list.error && !list.data ? null : (
          <KpiRow label="Expense figures" busy={list.loading}>
            <StatTile
              icon={ClockIcon}
              label="Waiting for approval"
              value={money(sumOf('pending'))}
              hint={countOf(countIn('pending'), 'expense')}
              tone={countIn('pending') > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              icon={WalletIcon}
              label="Approved, unpaid"
              value={money(sumOf('approved'))}
              hint={`${formatCount(countIn('approved'))} owed`}
            />
            <StatTile
              icon={CheckCircle2Icon}
              label="Paid in the period"
              value={money(sumOf('paid', true))}
              hint={countOf(countIn('paid', true), 'expense')}
            />
            <StatTile
              icon={XCircleIcon}
              label="Rejected in the period"
              value={formatCount(countIn('rejected', true))}
              tone={countIn('rejected', true) > 0 ? 'bad' : 'neutral'}
            />
          </KpiRow>
        )}

        {list.data && (list.error || list.lastError) && (
          <RefreshFailed
            quiet
            what="the expenses"
            error={list.error || list.lastError || ''}
            onRetry={list.reload}
          />
        )}
        {(approvals.error || approvals.lastError) && (
          <RefreshFailed
            what="pending expense approvals"
            error={approvals.error || approvals.lastError || ''}
            onRetry={approvals.reload}
          />
        )}
        {error && !rejecting && <Notice>{error}</Notice>}
        {partial && (
          <Notice tone="warn" size="xs">
            {unread > 0
              ? `${showingOf(readCount, readCount + unread, 'expense')}, the newest first.`
              : `Showing the newest ${countOf(readCount, 'expense')}.`}{' '}
            Older ones are not on the board or in the totals; open All expenses to see them.
          </Notice>
        )}
        {list.data && (
          <ExpenseBoardTools
            search={search}
            stage={stage}
            count={boardItems.length}
            total={scoped.length}
            setParam={setParam}
            firstPending={stale ? undefined : pending[0]?.id}
          />
        )}

        {list.error && !list.data ? (
          <LoadFailed
            title="Could not load the expenses"
            error={list.error}
            onRetry={list.reload}
          />
        ) : (
          <SplitView
            inspectorTitle="Spend by category"
            width="20rem"
            inspectorResetKeys={[from, to]}
            inspector={
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <p className={cn(chromeText.xs, 'mb-2 text-ink3')}>{periodTitle}</p>
                {totals.length === 0 ? (
                  <EmptyState
                    className="py-4"
                    icon={<PieChartIcon />}
                    title="No approved or paid expenses in the period"
                    hint="Pick a longer period, or approve the expenses waiting on the board."
                  />
                ) : (
                  <>
                    <BreakdownList
                      label="Booked spend by category"
                      tone="warn"
                      rows={totals.map((t) => ({
                        key: t.category,
                        name: categoryLabel(t.category),
                        detail: `${countOf(t.count, 'expense')} · ${formatPercent(booked > 0 ? (t.amount / booked) * 100 : 0, 0)}`,
                        value: money(t.amount),
                        share: totals[0] && totals[0].amount > 0 ? t.amount / totals[0].amount : 0,
                      }))}
                    />
                    <p className={cn(chromeText.xs, 'mt-3 border-t border-edge pt-2 text-ink3')}>
                      {money(booked)} approved or paid. Expenses still waiting for approval are not
                      counted.
                    </p>
                  </>
                )}
              </div>
            }
          >
            {view === 'list' ? (
              <ErpSection
                id="expense-list"
                title="Expenses"
                count={list.data ? boardItems.length : undefined}
                description={`Open expenses, and those paid or rejected in ${periodTitle}.`}
                landmark
                resetKeys={[from, to]}
              >
                <DataTable
                  label="Expenses by approval stage"
                  columns={listColumns}
                  rows={listRows}
                  rowKey={(e) => e.id}
                  loading={list.loading && !list.data}
                  sort={sort}
                  onSort={(next) => setParam({ sort: next ?? '' })}
                  activeKey={cursor.activeKey}
                  onRowActivate={(e) => setOpen(e.id)}
                  empty={{
                    icon: <ReceiptTextIcon />,
                    title: search || stage ? 'No matching expenses' : 'No expenses in this period',
                    hint:
                      search || stage
                        ? 'Clear filters to see all loaded expenses.'
                        : 'Open expenses and those paid or rejected in the period are listed here.',
                  }}
                />
              </ErpSection>
            ) : (
              <PanelBoundary what="the approval board" resetKeys={[from, to]}>
                <ErpBoard<ExpenseRow>
                  label="Expenses by approval stage"
                  headingLevel={2}
                  columns={columns}
                  items={boardItems}
                  itemKey={(e) => e.id}
                  columnOf={(e) => e.status}
                  loading={list.loading && !list.data}
                  emptyColumn="Nothing here"
                  canMove={canMove}
                  onMove={onMove}
                  renderCard={(e) => <ExpenseCard expense={e} money={money} onOpen={setOpen} />}
                />
              </PanelBoundary>
            )}
          </SplitView>
        )}
      </ErpStack>

      <ExpenseDetailSheet
        expenseId={openId}
        row={opened}
        review={index >= 0 && !stale ? { index, pending, onOpen: setOpen } : undefined}
        statusLabel={stageLabel}
        money={money}
        onClose={() => setOpen('')}
      />

      <RejectExpenseSheet
        item={rejecting?.item ?? null}
        blocked={Boolean(rejecting && (rejectionChanged || !canMove(rejecting.item, 'rejected')))}
        reason={reason}
        busy={busy}
        error={
          rejectionChanged
            ? 'This expense or its approval changed. Close this sheet and review it again.'
            : rejecting
              ? error
              : null
        }
        money={money}
        onReason={setReason}
        onReject={(item) =>
          void runMove(item, 'rejected', reason.trim()).then((moved) => {
            if (moved) setRejecting(null);
          })
        }
        onClose={() => {
          setRejecting(null);
          setError(null);
        }}
      />

      <DirectExpenseSheet
        mode={directMode}
        canRecordPaid={canRecordPaid}
        canRecordPetty={canRecordPetty}
        money={money}
        onModeChange={setDirectMode}
        onClose={() => setDirectMode(null)}
      />
    </ErpPage>
  );
}
