import { useMemo } from 'react';
import {
  AlertTriangleIcon,
  BrainCircuitIcon,
  CalendarRangeIcon,
  CheckCircle2Icon,
  GaugeIcon,
  ListOrderedIcon,
  PiggyBankIcon,
  ShoppingCartIcon,
  TargetIcon,
  WalletIcon,
} from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { announce, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { countOf, currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { localIsoDay } from '@erp/kit/days';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import {
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
  SeeAll,
} from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, KpiRow, LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { budgetLines, budgetSummary, type BudgetVsActualResponse } from '../lib/budgetVsActual';
import { fetchBudgetVsActual } from '../lib/budgetingApi';
import { budgetingPath, budgetStatusKey, latestBudgetsNote, percent } from '../lib/presentation';
import { BudgetList } from '../components/BudgetList';
import { RowsSkeleton } from '../components/RowsSkeleton';
import { WatchList } from '../components/WatchList';

/** How many of the most used lines "Lines to watch" lists. */
const WATCH_LIMIT = 6;

/** How many of the latest budgets the hub lists. */
const BUDGET_LIMIT = 12;

const ALL_CLOSED = 'Every listed budget is closed';

/**
 * Budgeting at a glance: this year's enforced budget against the posted
 * ledger and open purchase orders, the lines over or near their limit, and
 * every budget with its status, each opening in the planner.
 */
export default function BudgetingHubPage() {
  const can = useErpCan();
  const forecastingOn = areBackendCodesEnabled(
    ['forecasting'],
    useErpBootstrap().data?.enabledModules,
  );
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const year = Number(localIsoDay().slice(0, 4));
  const [showClosed, setShowClosed] = useScreenPref<boolean>('show-closed', true);

  const budgets = useErpResource<EntityPage>('entity:Budget:budgeting-hub', (signal) =>
    listEntities('Budget', {
      sort: '-fiscal_year',
      size: BUDGET_LIMIT,
      fields: ['name', 'fiscal_year', 'status', 'total_amount'],
      signal,
    }),
  );
  const canCompare = can('budget:view');
  const report = useErpResource<BudgetVsActualResponse>(
    canCompare ? `fn:getBudgetVsActual:hub:${year}` : null,
    (signal) => fetchBudgetVsActual(year, signal),
  );
  const lines = useMemo(
    () => budgetLines(report.data, currencyMinorUnits(currency)),
    [currency, report.data],
  );
  const summary = useMemo(() => budgetSummary(lines), [lines]);
  const watch = useMemo(
    () =>
      lines
        .filter((l) => l.health !== 'ok')
        .sort((a, b) => b.usedPct - a.usedPct)
        .slice(0, WATCH_LIMIT),
    [lines],
  );
  const attention = summary.over + summary.near;
  const loading = report.loading && !report.data;

  const allBudgets = useMemo(() => budgets.data?.items ?? [], [budgets.data]);
  const totalBudgets = Math.max(budgets.data?.total ?? 0, allBudgets.length);
  const listed = useMemo(
    () =>
      showClosed ? allBudgets : allBudgets.filter((b) => budgetStatusKey(b['status']) !== 'closed'),
    [allBudgets, showClosed],
  );
  const toggleClosed = (next: boolean) => {
    setShowClosed(next);
    const allClosed =
      allBudgets.length > 0 && allBudgets.every((b) => budgetStatusKey(b['status']) === 'closed');
    if (!next && allClosed) announce(ALL_CLOSED);
  };

  return (
    <ErpPage
      size="large"
      icon={PiggyBankIcon}
      eyebrow="Budgeting"
      title="Budgeting"
      description="This year’s budget against what was spent and committed, the lines to watch, and every budget in the planner."
      actions={
        <>
          {can('budget:create') && (
            <NewButton noun="budget" to={budgetingPath('budgets', 'new=1')} />
          )}
          <ButtonLink
            size="sm"
            variant="quiet"
            to={budgetingPath('planner')}
            icon={<CalendarRangeIcon className="size-3.5" />}
          >
            Planner
          </ButtonLink>
          <RefreshButton
            loading={budgets.loading || report.loading}
            updatedAt={[budgets.updatedAt, ...(canCompare ? [report.updatedAt] : [])]}
            onClick={() => {
              budgets.reload();
              report.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        {report.error && report.data && (
          <RefreshFailed
            quiet
            what="the latest budget figures"
            error={report.error}
            onRetry={report.reload}
          />
        )}
        {loading ? (
          <KpiStripSkeleton count={5} />
        ) : report.data ? (
          <PanelBoundary what="the budget figures">
            <KpiRow label={`Budget figures for ${year}`} busy={report.loading}>
              <StatTile
                icon={WalletIcon}
                label={`Budgeted ${year}`}
                value={money(summary.budgeted)}
                hint={countOf(lines.length, 'enforced line')}
                to={budgetingPath('budget-vs-actual', `year=${year}`)}
              />
              <StatTile
                icon={TargetIcon}
                label="Spent"
                value={money(summary.actual)}
                hint="Posted to the ledger"
              />
              <StatTile
                icon={ShoppingCartIcon}
                label="Committed"
                value={money(summary.encumbered)}
                hint="Open purchase orders"
              />
              <StatTile
                icon={GaugeIcon}
                label="Used"
                value={percent(summary.usedPct)}
                hint={`${money(summary.available)} left`}
                tone={summary.available < 0 ? 'bad' : summary.usedPct >= 90 ? 'warn' : 'neutral'}
              />
              <StatTile
                icon={AlertTriangleIcon}
                label="Over budget"
                value={formatCount(summary.over)}
                hint={`${formatCount(summary.near)} near the limit`}
                tone={summary.over > 0 ? 'bad' : summary.near > 0 ? 'warn' : 'good'}
                to={budgetingPath('budget-vs-actual', `year=${year}&show=over`)}
              />
            </KpiRow>
          </PanelBoundary>
        ) : null}

        <SplitView
          inspectorTitle="Go to"
          prefKey="go-to"
          width="20rem"
          inspector={
            <ErpGrid as="ul" min="14rem" label="Budgeting screens" className="p-2">
              <li>
                <HubLink
                  to={budgetingPath('planner')}
                  icon={CalendarRangeIcon}
                  title="Budget planner"
                  hint="Plan each account month by month"
                />
              </li>
              <li>
                <HubLink
                  to={budgetingPath('budget-vs-actual', `year=${year}`)}
                  icon={TargetIcon}
                  title="Budget against actual"
                  hint="Every enforced line against the ledger"
                />
              </li>
              <li>
                <HubLink
                  to={budgetingPath('lines')}
                  icon={ListOrderedIcon}
                  title="Budget lines"
                  hint="Approve and lock lines"
                />
              </li>
              {forecastingOn && can('forecastmodels:view') && (
                <li>
                  <HubLink
                    to={budgetingPath('forecast-models')}
                    icon={BrainCircuitIcon}
                    title="Demand forecasts"
                    hint="Train and publish forecasts from stock movements"
                  />
                </li>
              )}
            </ErpGrid>
          }
        >
          <ErpStack>
            <ErpSection
              title="Lines to watch"
              icon={AlertTriangleIcon}
              landmark
              count={report.data ? attention : undefined}
              description={
                attention > WATCH_LIMIT
                  ? `The ${formatCount(WATCH_LIMIT)} most used of ${formatCount(attention)} lines over or near their limit.`
                  : undefined
              }
              actions={
                report.data && lines.length > 0 ? (
                  <SeeAll to={budgetingPath('budget-vs-actual', `year=${year}`)}>Every line</SeeAll>
                ) : undefined
              }
            >
              {report.error && !report.data ? (
                <LoadFailed
                  title="Could not compare the budget with the ledger"
                  error={report.error}
                  onRetry={report.reload}
                  bare
                />
              ) : loading ? (
                <RowsSkeleton label="Checking the budget" rows={3} />
              ) : lines.length === 0 ? (
                <EmptyState
                  icon={<TargetIcon />}
                  title={`No approved budget lines for ${year} yet`}
                  hint="Approved and locked lines are compared with the ledger here."
                  action={
                    <ButtonLink variant="primary" to={budgetingPath('planner')}>
                      Open the planner
                    </ButtonLink>
                  }
                />
              ) : watch.length === 0 ? (
                <p
                  className={cn(
                    chromeText.sm,
                    'flex items-center gap-2 p-[var(--erp-panel-pad,0.75rem)] text-ink3',
                  )}
                >
                  <CheckCircle2Icon aria-hidden="true" className="size-4 shrink-0 text-good" />
                  Every line is within its budget.
                </p>
              ) : (
                <WatchList lines={watch} money={money} />
              )}
            </ErpSection>

            <ErpSection
              title="Budgets"
              icon={PiggyBankIcon}
              landmark
              count={budgets.data ? (showClosed ? totalBudgets : listed.length) : undefined}
              description={latestBudgetsNote(allBudgets.length, totalBudgets, showClosed)}
              resetKeys={[showClosed]}
              actions={
                <>
                  <ErpSwitch label="Show closed" checked={showClosed} onChange={toggleClosed} />
                  {totalBudgets > allBudgets.length && (
                    <SeeAll to={budgetingPath('budgets')}>All budgets</SeeAll>
                  )}
                </>
              }
            >
              {budgets.error && budgets.data && (
                <RefreshFailed
                  quiet
                  what="the latest budgets"
                  error={budgets.error}
                  onRetry={budgets.reload}
                  className="m-[var(--erp-panel-pad,0.75rem)]"
                />
              )}
              {budgets.error && !budgets.data ? (
                <LoadFailed
                  title="Could not load the budgets"
                  error={budgets.error}
                  onRetry={budgets.reload}
                  bare
                />
              ) : !budgets.data ? (
                <RowsSkeleton label="Loading the budgets" />
              ) : allBudgets.length === 0 ? (
                <EmptyState
                  icon={<PiggyBankIcon />}
                  title="No budgets yet"
                  hint="Create a budget for the fiscal year, then plan its months."
                  action={
                    can('budget:create') ? (
                      <NewButton
                        noun="budget"
                        to={budgetingPath('budgets', 'new=1')}
                        shortcut={false}
                      />
                    ) : undefined
                  }
                />
              ) : listed.length === 0 ? (
                <EmptyState
                  className="py-6"
                  {...noMatchesEmpty({
                    icon: <PiggyBankIcon />,
                    title: ALL_CLOSED,
                    hint: 'Closed budgets are hidden.',
                    clearLabel: 'Show closed budgets',
                    onClear: () => setShowClosed(true),
                  })}
                />
              ) : (
                <BudgetList budgets={listed} money={money} />
              )}
            </ErpSection>
          </ErpStack>
        </SplitView>
      </ErpStack>
    </ErpPage>
  );
}
