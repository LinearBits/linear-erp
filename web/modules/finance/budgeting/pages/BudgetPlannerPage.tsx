import { useCallback, useDeferredValue, useMemo, useState } from 'react';
import { CalendarRangeIcon, PiggyBankIcon, PlusIcon, TargetIcon } from 'lucide-react';
import {
  announce,
  Chip,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { countOf, currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { isCellEditable, type GridCell } from '../lib/budgetGrid';
import { textOf } from '../lib/fields';
import type { PlanKind } from '../lib/planAccounts';
import { budgetingPath, budgetStatus } from '../lib/presentation';
import { usePlannerData } from '../lib/usePlannerData';
import { usePlanWriter } from '../lib/usePlanWriter';
import { AddAccountSelect } from '../components/AddAccountSelect';
import { PlanForecast } from '../components/PlanForecast';
import { PlanGrid } from '../components/PlanGrid';
import { PlanSummary } from '../components/PlanSummary';
import { RowsSkeleton } from '../components/RowsSkeleton';
import { ToolbarSelect } from '../components/ToolbarSelect';

const KINDS: readonly { readonly value: PlanKind; readonly label: string }[] = [
  { value: 'expense', label: 'Costs' },
  { value: 'revenue', label: 'Revenue' },
  { value: 'all', label: 'All accounts' },
];
const KIND_VALUES = KINDS.map((k) => k.value);
const QUARTERS = ['', '1', '2', '3', '4'] as const;

/**
 * A budget as a grid of accounts by month: type an amount into a month to
 * create or change that month's draft budget line, or a yearly total to
 * spread it evenly. Below, each month's budget against the posted ledger and
 * a forecast of the year at the recent pace.
 */
export default function BudgetPlannerPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = useCallback((value: number) => formatMoney(value, currency), [currency]);
  const compactMoney = useCallback(
    (value: number) => formatMoney(value, currency, true),
    [currency],
  );
  const [picked, setPicked] = useQueryParam('budget', '');
  const [quarter, setQuarter] = useQueryParam('quarter', '', { allowed: QUARTERS });
  const [kind, setKind] = useQueryParam<PlanKind>('kind', 'expense', { allowed: KIND_VALUES });
  const [query, setQuery] = useQueryText('q');
  const shownQuery = useDeferredValue(query);
  const [extra, setExtra] = useState<readonly string[]>([]);
  const [showActuals, setShowActuals] = useScreenPref<boolean>('grid-actuals', false);
  const canSeeActuals = can('journalentry:view');
  const {
    budgets,
    lines,
    accounts,
    actual,
    budgetList,
    budget,
    budgetId,
    year,
    closed,
    pending,
    currentMonth,
    reached,
    accountInfo,
    accountLabel,
    grid,
    rows,
    series,
    addable,
    lineCount,
    complete,
    loading: planLoading,
    reload,
  } = usePlannerData({
    picked,
    kind,
    query: shownQuery,
    extra,
    today: localIsoDay(),
    canSeeActuals,
    decimals,
  });
  const first = quarter ? (Number(quarter) - 1) * 3 : 0;
  const visibleMonths = quarter ? grid.months.slice(first, first + 3) : grid.months;
  const shownTotal = useMemo(() => rows.reduce((s, r) => s + r.total, 0), [rows]);
  const readOnly = closed || pending;
  const canCreate = can('budget:create') && !readOnly && complete;
  const canUpdate = can('budget:update') && !readOnly;

  const editableFor = (cell: GridCell | undefined) =>
    isCellEditable(cell) && (cell?.line ? canUpdate : canCreate);

  const { error, isSaving, writeCell, spreadRow, fillBlanks } = usePlanWriter({
    budgetId,
    year,
    months: grid.months,
    accountLabel,
    money,
    reloading: lines.loading,
    readFailed: lines.error !== null,
    reload: lines.reload,
    decimals,
  });

  const status = budgetStatus(budget?.['status']);
  const planFailed = Boolean((lines.error && !lines.data) || (accounts.error && !accounts.data));
  const actualsOffered = canSeeActuals && reached > 0;
  const readsActuals = actualsOffered && budgetId !== '';
  const budgetsStale =
    budgets.error && budgets.data ? (
      <RefreshFailed
        quiet
        what="the latest budgets"
        error={budgets.error}
        onRetry={budgets.reload}
      />
    ) : null;

  return (
    <ErpPage
      icon={CalendarRangeIcon}
      eyebrow="Budgeting"
      title="Budget planner"
      description="Plan a budget month by month for each account, then follow it against the posted books and a forecast of the year."
      actions={
        <>
          {can('budget:create') && (
            <NewButton noun="budget" to={budgetingPath('budgets', 'new=1')} />
          )}
          <ButtonLink
            size="sm"
            variant="quiet"
            to={budgetingPath(
              'budget-vs-actual',
              `year=${year}${budgetId ? `&budget=${encodeURIComponent(budgetId)}` : ''}`,
            )}
            icon={<TargetIcon className="size-3.5" />}
          >
            Against actual
          </ButtonLink>
          <RefreshButton
            loading={lines.loading || budgets.loading || accounts.loading || actual.loading}
            updatedAt={[
              budgets.updatedAt,
              lines.updatedAt,
              accounts.updatedAt,
              ...(readsActuals ? [actual.updatedAt] : []),
            ]}
            onClick={reload}
          />
        </>
      }
    >
      {budgets.error && !budgets.data ? (
        <LoadFailed
          title="Could not load the budgets"
          error={budgets.error}
          onRetry={budgets.reload}
        />
      ) : budgets.data && budgetList.length === 0 ? (
        <ErpStack>
          {budgetsStale}
          <FirstVisitOrArchived
            entity="Budget"
            scope="budgeting-planner"
            plural="budgets"
            icon={PiggyBankIcon}
            listPath={budgetingPath('budgets')}
            action={
              can('budget:create') && (
                <NewButton noun="budget" to={budgetingPath('budgets', 'new=1')} shortcut={false} />
              )
            }
          >
            <EmptyStatePresentational
              icon={PiggyBankIcon}
              title={can('budget:create') ? 'Create your first budget' : 'No budgets yet'}
              description={
                can('budget:create')
                  ? 'Create a budget for a fiscal year, then plan its months here.'
                  : 'Budgets show here to plan month by month once one is created.'
              }
            >
              {can('budget:create') && (
                <NewButton noun="budget" to={budgetingPath('budgets', 'new=1')} shortcut={false} />
              )}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        </ErpStack>
      ) : (
        <ErpStack>
          {budget && (
            <RecordAutomationBar
              entity="Budget"
              recordLabel={textOf(budget['name'])}
              record={budget}
            />
          )}
          <ErpToolbar
            label="Plan options"
            print="params"
            sticky
            stickyFrom="lg"
            start={
              <>
                <ToolbarSelect
                  label="Budget"
                  className="max-w-[18rem]"
                  value={budgetId}
                  onChange={(next) => {
                    setExtra([]);
                    setPicked(next, { push: true });
                  }}
                  disabled={!budgets.data}
                >
                  {budgetList.map((b) => (
                    <option key={String(b.id)} value={String(b.id)}>
                      {textOf(b['name'])} · {textOf(b['fiscal_year'])}
                    </option>
                  ))}
                </ToolbarSelect>
                <ToolbarSelect
                  label="Months"
                  value={quarter}
                  onChange={(next) =>
                    setQuarter(QUARTERS.find((q) => q === next) ?? '', { push: true })
                  }
                >
                  <option value="">Full year</option>
                  {QUARTERS.slice(1).map((q) => (
                    <option value={q} key={q}>
                      Q{q}
                    </option>
                  ))}
                </ToolbarSelect>
                <Segments<PlanKind>
                  label="Accounts"
                  options={KINDS}
                  value={kind}
                  onChange={(next) => setKind(next, { push: true })}
                />
                <SearchField
                  label="Find an account"
                  value={query}
                  onChange={(next) => setQuery(next)}
                  printLabel="Accounts matching"
                  className="w-full sm:w-52"
                  slashFocus
                />
                {budget && (
                  <Chip tone={status.tone}>
                    {readOnly ? `${status.label}: read only` : status.label}
                  </Chip>
                )}
              </>
            }
            end={
              <>
                {actualsOffered && (
                  <ErpSwitch
                    label="Show posted amounts"
                    checked={showActuals}
                    onChange={setShowActuals}
                  />
                )}
                <ReportCsvButton
                  title={`Budget ${textOf(budget?.['name'])} ${year}`}
                  header={[
                    'Account',
                    ...visibleMonths.map((m) => m.label),
                    'Other periods',
                    'Year total',
                  ]}
                  rows={() =>
                    rows.map((r) => [
                      accountLabel(r.accountId),
                      ...visibleMonths.map((m) => (r.cells[m.key]?.amount ?? 0).toFixed(decimals)),
                      r.other.toFixed(decimals),
                      r.total.toFixed(decimals),
                    ])
                  }
                  disabled={rows.length === 0}
                />
              </>
            }
          />

          {!planFailed && (
            <PanelBoundary what="the budget figures" resetKeys={[budgetId, kind, shownQuery]}>
              <PlanSummary
                loading={planLoading}
                busy={lines.loading || actual.loading}
                budgeted={shownTotal}
                accounts={rows.length}
                lines={lineCount}
                series={series}
                actualsReady={Boolean(actual.data)}
                reachedLabel={reached > 0 ? (grid.months[reached - 1]?.label ?? '') : null}
                overIsBad={kind !== 'revenue'}
                money={money}
              />
            </PanelBoundary>
          )}

          {error && (
            <p
              role="alert"
              className={cn(
                chromeText.sm,
                'rounded-[var(--radius)] border border-bad/40 bg-badbg px-3 py-2 text-bad',
              )}
            >
              {error}
            </p>
          )}
          {budgetsStale}
          {lines.error && lines.data && (
            <RefreshFailed
              quiet
              what="the latest budget lines"
              error={lines.error}
              onRetry={lines.reload}
            />
          )}
          {accounts.error && accounts.data && (
            <RefreshFailed
              quiet
              what="the latest accounts"
              error={accounts.error}
              onRetry={accounts.reload}
            />
          )}
          {lines.data && !complete && (
            <p className={cn(chromeText.xs, 'text-warn')}>
              Only the latest {countOf(lines.data.items.length, 'budget line')} are read and some of
              this budget’s lines are left out: its figures are short, and new lines cannot be added
              here.
            </p>
          )}

          <ErpSection
            id="plan"
            title={`Plan for ${year}`}
            icon={CalendarRangeIcon}
            landmark
            count={lines.data && accounts.data ? rows.length : undefined}
            description={
              quarter
                ? 'The quarter shows three months. Year includes all months and other periods. Use the full year to spread a yearly total.'
                : 'A month holds one draft line per account; approved and locked lines are read only. Typing a yearly total spreads it evenly over the months.'
            }
            resetKeys={[budgetId, kind, shownQuery]}
            actions={
              canCreate && addable.length > 0 ? (
                <AddAccountSelect
                  accounts={addable}
                  onAdd={(next) => {
                    setExtra((current) => [...current, next]);
                    if (query) setQuery('');
                    announce(`${accountLabel(next)} added to the plan.`);
                  }}
                />
              ) : undefined
            }
          >
            {lines.error && !lines.data ? (
              <LoadFailed
                title="Could not load the budget lines"
                error={lines.error}
                onRetry={lines.reload}
                bare
              />
            ) : accounts.error && !accounts.data ? (
              <LoadFailed
                title="Could not load the accounts"
                error={accounts.error}
                onRetry={accounts.reload}
                bare
              />
            ) : planLoading ? (
              <RowsSkeleton label="Loading the plan" rows={5} />
            ) : rows.length === 0 && shownQuery.trim() ? (
              <NoMatches
                bare
                query={shownQuery}
                title={`No account matches “${shownQuery.trim()}”`}
                hint="Search by account code or name."
                clearLabel="Clear search"
                onClear={() => setQuery('')}
              />
            ) : rows.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<PlusIcon />}
                title="Nothing planned for these accounts"
                hint={
                  canCreate
                    ? 'Add an account, then type an amount into a month or a yearly total.'
                    : 'Budget lines on these accounts appear here.'
                }
              />
            ) : (
              <PlanGrid
                key={`${budgetId}:${quarter}`}
                year={year}
                months={visibleMonths}
                rows={rows}
                currentMonth={currentMonth}
                accountLabel={accountLabel}
                spendsAgainstBudget={(id) => accountInfo.get(id)?.type !== 'revenue'}
                money={money}
                compactMoney={compactMoney}
                editableFor={editableFor}
                canSpread={!quarter && (canCreate || canUpdate)}
                isSaving={isSaving}
                onCommit={writeCell}
                onSpread={spreadRow}
                onFill={canCreate && !lines.loading && !lines.error ? fillBlanks : undefined}
                actuals={actualsOffered && showActuals ? (actual.data ?? null) : null}
                decimals={decimals}
              />
            )}
          </ErpSection>

          {canSeeActuals && rows.length > 0 && (
            <PlanForecast
              actual={actual}
              points={series.points}
              money={money}
              compactMoney={compactMoney}
              resetKeys={[budgetId, kind, shownQuery]}
            />
          )}
        </ErpStack>
      )}
    </ErpPage>
  );
}
