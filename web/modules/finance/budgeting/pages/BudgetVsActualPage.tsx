import { useCallback, useDeferredValue, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangleIcon,
  GaugeIcon,
  ListOrderedIcon,
  PiggyBankIcon,
  ShoppingCartIcon,
  TargetIcon,
  WalletIcon,
} from 'lucide-react';
import { announce } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { countOf, currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  budgetLines,
  budgetSummary,
  filterBudgetLines,
  isRevenueLine,
  LINE_SHOWS,
  LINE_SORTS,
  parseYear,
  sortBudgetLines,
  yearOptions,
  type BudgetLineView,
  type BudgetVsActualResponse,
  type LineShow,
} from '../lib/budgetVsActual';
import { fetchBudgetVsActual } from '../lib/budgetingApi';
import { budgetingPath, lineHealthLabel, percent, shownLinesNote } from '../lib/presentation';
import { budgetLineColumns, isoDay } from '../components/lineColumns';
import { ToolbarSelect } from '../components/ToolbarSelect';

const CSV_HEADER = [
  'Budget',
  'Line',
  'Account',
  'From',
  'To',
  'Budgeted',
  'Actual',
  'Budget less actual',
  'On order',
  'Left',
  'Used %',
  'Status',
];

function noLinesHint(show: LineShow, query: string, showUnused: boolean): string {
  if (show !== 'all' && !query.trim()) {
    return `No line is ${show === 'over' ? 'over its budget' : 'near its limit'}.`;
  }
  return showUnused
    ? 'Search by budget, line, or account.'
    : 'Change the search or show unused lines.';
}

/**
 * Budget against actual for a fiscal year (`getBudgetVsActual`): each
 * enforced budget line against the posted ledger on its account over its own
 * period, what purchase orders have committed, and what is left.
 */
export default function BudgetVsActualPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const navigate = useNavigate();
  const money = useCallback((value: number) => formatMoney(value, currency), [currency]);
  const thisYear = Number(localIsoDay().slice(0, 4));
  const [rawYear, setRawYear] = useQueryParam('year', '');
  const [budget, setBudget] = useQueryParam('budget', '');
  const [orders, setOrders] = useQueryParam('orders', '');
  const year = parseYear(rawYear, thisYear);
  const [show, setShow] = useQueryParam<LineShow>('show', 'all', { allowed: LINE_SHOWS });
  const [query, setQuery] = useQueryText('q');
  const shownQuery = useDeferredValue(query);
  const [sort, setSort] = useScreenPref<string>('sort', '', { allowed: LINE_SORTS });
  const [showUnused, setShowUnused] = useScreenPref<boolean>('show-unused', true);

  const report = useErpResource<BudgetVsActualResponse>(`fn:getBudgetVsActual:${year}`, (signal) =>
    fetchBudgetVsActual(year, signal),
  );
  const all = useMemo(() => budgetLines(report.data, decimals), [report.data, decimals]);
  const budgets = useMemo(
    () => new Map(all.map((line) => [line.budget_id, line.budget_name])),
    [all],
  );
  const lines = useMemo(
    () => (budget ? all.filter((line) => line.budget_id === budget) : all),
    [all, budget],
  );
  const summary = useMemo(() => budgetSummary(lines), [lines]);
  const searched = useMemo(
    () =>
      filterBudgetLines(
        lines,
        { health: 'all', query: shownQuery, unused: showUnused },
        decimals,
      ).filter((line) => orders !== '1' || line.encumbered > 0),
    [lines, shownQuery, showUnused, decimals, orders],
  );
  const searchedSummary = useMemo(() => budgetSummary(searched), [searched]);
  const shown = useMemo(
    () =>
      sortBudgetLines(show === 'all' ? searched : searched.filter((l) => l.health === show), sort),
    [searched, show, sort],
  );
  const shownSummary = useMemo(() => budgetSummary(shown), [shown]);
  const columns = useMemo(() => budgetLineColumns(money), [money]);
  const note = report.data
    ? shownLinesNote(shown.length, all.length, {
        show,
        query: shownQuery,
        unusedHidden: !showUnused,
        budgetName: budget ? budgets.get(budget) : undefined,
        ordersOnly: orders === '1',
      })
    : undefined;
  const openLine = useCallback(
    (line: BudgetLineView) =>
      void navigate(budgetingPath('lines', `record=${encodeURIComponent(line.line_id)}`)),
    [navigate],
  );
  const { activeKey } = useListCursor(shown, (l) => l.line_id, { onOpen: openLine });
  const clearFilters = () => {
    setShow('all');
    setBudget('');
    setOrders('');
    setQuery('');
    setShowUnused(true);
  };
  const sortLines = (next: string | undefined) => {
    setSort(next ?? '');
    if (!next) announce('Lines back in report order.');
  };

  return (
    <ErpPage
      icon={PiggyBankIcon}
      eyebrow="Budgeting"
      title="Budget against actual"
      description="Each approved budget line against what the ledger shows for its account over its period, and what purchase orders have committed."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'budgeting.overage_policy',
              title: 'Budget overage policy',
            }}
          >
            Overage policy flow
          </LogicFlowButton>
          <ButtonLink size="sm" variant="quiet" to={budgetingPath('budgets')}>
            Budgets
          </ButtonLink>
          <RefreshButton
            loading={report.loading}
            onClick={report.reload}
            updatedAt={report.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Report options"
          print="params"
          sticky
          stickyFrom="lg"
          start={
            <>
              <ToolbarSelect
                label="Fiscal year"
                value={year}
                onChange={(next) =>
                  setRawYear(Number(next) === thisYear ? '' : next, {
                    push: true,
                    resets: ['budget'],
                  })
                }
              >
                {yearOptions(thisYear, year).map((y) => (
                  <option key={y} value={y}>
                    {y}
                  </option>
                ))}
              </ToolbarSelect>
              {(budgets.size > 1 || budget) && (
                <ToolbarSelect
                  label="Budget"
                  value={budget}
                  onChange={(next) => setBudget(next, { push: true })}
                >
                  <option value="">All budgets</option>
                  {budget && !budgets.has(budget) && (
                    <option value={budget}>No approved lines for this budget</option>
                  )}
                  {[...budgets].map(([id, name]) => (
                    <option key={id} value={id}>
                      {name || id}
                    </option>
                  ))}
                </ToolbarSelect>
              )}
              <Segments<LineShow>
                label="Show lines"
                options={[
                  { value: 'all', label: 'All', count: searched.length },
                  { value: 'over', label: 'Over budget', count: searchedSummary.over, tone: 'bad' },
                  {
                    value: 'near',
                    label: 'Near the limit',
                    count: searchedSummary.near,
                    tone: 'warn',
                  },
                ]}
                value={show}
                onChange={(next) => setShow(next, { push: true })}
              />
              <SearchField
                label="Find a line or account"
                printLabel="Lines matching"
                value={query}
                onChange={(next) => setQuery(next)}
                className="w-full sm:w-56"
                slashFocus
              />
            </>
          }
          end={
            <>
              <ErpSwitch label="Show unused lines" checked={showUnused} onChange={setShowUnused} />
              <ErpSwitch
                label="On order only"
                checked={orders === '1'}
                onChange={(checked) => setOrders(checked ? '1' : '')}
              />
              <ReportCsvButton
                title={`Budget against actual ${year}`}
                header={CSV_HEADER}
                rows={() =>
                  shown.map((l) => [
                    l.budget_name,
                    l.line_name,
                    l.account,
                    isoDay(l.period_start),
                    isoDay(l.period_end),
                    l.budgeted.toFixed(decimals),
                    l.actual.toFixed(decimals),
                    l.variance.toFixed(decimals),
                    l.encumbered.toFixed(decimals),
                    l.available.toFixed(decimals),
                    l.usedPct.toFixed(1),
                    lineHealthLabel(l),
                  ])
                }
                disabled={shown.length === 0}
              />
            </>
          }
        />

        {report.error && report.data && (
          <RefreshFailed
            quiet
            what="the latest figures"
            error={report.error}
            onRetry={report.reload}
          />
        )}
        {report.loading && !report.data ? (
          <KpiStripSkeleton count={6} />
        ) : report.data ? (
          <PanelBoundary what="the budget figures" resetKeys={[year]}>
            <KpiRow label="Budget summary" busy={report.loading}>
              <StatTile
                icon={TargetIcon}
                label="Budgeted"
                value={money(summary.budgeted)}
                hint={countOf(lines.length, 'line')}
              />
              <StatTile
                icon={WalletIcon}
                label="Actual"
                value={money(summary.actual)}
                hint="Posted to the ledger"
              />
              <StatTile
                icon={ShoppingCartIcon}
                label="On order"
                value={money(summary.encumbered)}
                hint="Approved purchase orders"
              />
              <StatTile
                icon={PiggyBankIcon}
                label="Left"
                value={money(summary.available)}
                tone={summary.available < 0 ? 'bad' : 'good'}
              />
              <StatTile
                icon={GaugeIcon}
                label="Used"
                value={percent(summary.usedPct)}
                tone={summary.usedPct > 100 ? 'bad' : summary.usedPct >= 90 ? 'warn' : 'neutral'}
                hint="Actual and on order over budgeted"
              />
              <StatTile
                icon={AlertTriangleIcon}
                label="Lines over budget"
                value={formatCount(summary.over)}
                tone={summary.over > 0 ? 'bad' : 'neutral'}
                hint={summary.near > 0 ? `${formatCount(summary.near)} near the limit` : undefined}
              />
            </KpiRow>
          </PanelBoundary>
        ) : null}

        <ErpSection
          id="lines"
          title="Budget lines"
          icon={ListOrderedIcon}
          landmark
          count={report.data ? shown.length : undefined}
          description={note}
          resetKeys={[year, budget, orders, show, shownQuery, showUnused, sort]}
        >
          {report.error && !report.data ? (
            <LoadFailed
              title="Could not load budget against actual"
              error={report.error}
              onRetry={report.reload}
              bare
            />
          ) : (
            <>
              <p role="status" className="sr-only">
                {note ?? ''}
              </p>
              <DataTable
                label={`Budget against actual, ${year}`}
                columns={columns}
                rows={shown}
                rowKey={(l) => l.line_id}
                loading={report.loading}
                sort={sort || undefined}
                onSort={sortLines}
                sortClearable
                onRowActivate={openLine}
                activeKey={activeKey}
                footer={
                  <tr>
                    <th scope="row" colSpan={2} className="text-start font-semibold">
                      {shown.some(isRevenueLine) ? 'Total costs (revenue lines left out)' : 'Total'}
                    </th>
                    <td className="erp-num">{money(shownSummary.budgeted)}</td>
                    <td className="erp-num">{money(shownSummary.actual)}</td>
                    <td className="erp-num">
                      {money(shownSummary.budgeted - shownSummary.actual)}
                    </td>
                    <td className="erp-num">{money(shownSummary.encumbered)}</td>
                    <td
                      className={
                        shownSummary.available < 0
                          ? 'erp-num font-semibold text-bad'
                          : 'erp-num font-semibold text-ink'
                      }
                    >
                      {money(shownSummary.available)}
                    </td>
                    <td className="erp-num text-ink2">{percent(shownSummary.usedPct)}</td>
                  </tr>
                }
                empty={
                  all.length === 0
                    ? {
                        icon: <PiggyBankIcon />,
                        title: `No approved budget lines for ${year}`,
                        hint: 'Approve a budget and its lines; approved and locked lines are compared with the ledger here.',
                        action: (
                          <ButtonLink variant="primary" to={budgetingPath('lines')}>
                            Budget lines
                          </ButtonLink>
                        ),
                      }
                    : noMatchesEmpty({
                        query: shownQuery,
                        onClear: clearFilters,
                        title: shownQuery.trim()
                          ? `No line matches “${shownQuery.trim()}”`
                          : 'No line matches',
                        hint:
                          orders === '1'
                            ? 'No matching lines have outstanding purchase orders.'
                            : noLinesHint(show, shownQuery, showUnused),
                      })
                }
              />
            </>
          )}
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}
