import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertTriangleIcon,
  BuildingIcon,
  CircleDollarSignIcon,
  HelpCircleIcon,
  NetworkIcon,
  PlusIcon,
  UsersIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import {
  countOf,
  currencyMinorUnits,
  formatCount,
  formatList,
  formatMoney,
  formatPercent,
  showingOf,
} from '@erp/kit/format';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { costCenterReport, linesWithActivity } from '../lib/costCenters';
import { listPeriodExpenses, type PeriodExpenses } from '../lib/expenseReads';
import { financePath, recordPath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import { PeriodControls } from '../ui/PeriodControls';
import { CELL, HEAD_CELL, NUM_HEAD, PanelSkeleton } from '../ui/ReportParts';
import { usePeriodRange } from '../ui/usePeriodRange';

const NONE: readonly ErpRecord[] = [];
const EXPENSE_FIELDS = ['paid_by', 'amount', 'expense_date', 'status'] as const;

/**
 * Spend by cost center over a period. Postings carry no cost center, so an
 * expense counts toward the cost center of the department of the employee
 * who paid it; department budgets roll up the same way.
 */
export default function CostCenterSpendPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('ytd', 'off');
  const { from, to } = period.range;
  const [activeOnly, setActiveOnly] = useScreenPref<boolean>('activeOnly', false);

  const centers = useErpResource<EntityPage>('entity:CostCenter:finance-spend', (signal) =>
    listEntities('CostCenter', {
      sort: 'code',
      size: 500,
      fields: ['code', 'name', 'parent_id', 'status'],
      signal,
    }),
  );
  const enabled = useErpBootstrap().data?.enabledModules;
  const hrOn = !enabled || enabled.size === 0 || enabled.has('hr');
  const departments = useErpResource<EntityPage>(
    hrOn && can('department:view') ? 'entity:Department:finance-cost-centers' : null,
    (signal) =>
      listEntities('Department', {
        sort: 'name',
        size: 500,
        fields: ['name', 'cost_center', 'budget'],
        signal,
      }),
  );
  const employees = useErpResource<readonly ErpRecord[]>(
    hrOn && can('employee:view') ? 'entity:Employee:finance-cost-centers' : null,
    async (signal) => {
      const out: ErpRecord[] = [];
      for (let page = 1; page <= 5; page += 1) {
        const res = await listEntities('Employee', {
          sort: 'full_name',
          page,
          size: 200,
          fields: ['department_id'],
          signal,
        });
        out.push(...res.items);
        if (res.items.length === 0 || (!res.hasMore && out.length >= res.total)) break;
      }
      return out;
    },
  );
  const expenses = useErpResource<PeriodExpenses>(
    can('expense:view') && !period.problem
      ? `entity:Expense:finance-cost-centers:${from}:${to}`
      : null,
    (signal) => listPeriodExpenses(['approved', 'paid'], from, to, EXPENSE_FIELDS, signal),
  );
  const expensesRead = expenses.data?.items.length ?? 0;
  const expensesUnread = Math.max(0, (expenses.data?.total ?? 0) - expensesRead);

  const report = useMemo(
    () =>
      costCenterReport({
        centers: centers.data?.items ?? NONE,
        departments: departments.data?.items ?? NONE,
        employees: employees.data ?? NONE,
        expenses: expenses.data?.items ?? NONE,
        from,
        to,
      }),
    [centers.data, departments.data, employees.data, expenses.data, from, to],
  );
  const lines = useMemo(
    () => (activeOnly ? linesWithActivity(report.lines) : report.lines),
    [report.lines, activeOnly],
  );
  const budgetTotal = report.lines
    .filter((l) => l.depth === 0)
    .reduce((s, l) => s + l.totalBudget, 0);
  const missing = [
    !can('department:view') || departments.error ? 'departments' : '',
    !can('employee:view') || employees.error ? 'employees' : '',
    !can('expense:view') || expenses.error ? 'expenses' : '',
  ].filter(Boolean);
  const loading = (centers.loading && !centers.data) || (expenses.loading && !expenses.data);

  return (
    <ErpPage
      icon={NetworkIcon}
      eyebrow="Finance"
      title="Spend by cost center"
      description="Approved and paid expenses by the cost center of the department that spent them, against department budgets."
      actions={
        <>
          <ReportCsvButton
            title={`Cost center spend ${from} ${to}`}
            header={[
              'Code',
              'Cost center',
              'Departments',
              'People',
              'Spend',
              'Spend with sub-centers',
              'Budget with sub-centers',
            ]}
            rows={() =>
              lines.map((l) => [
                l.code,
                `${'  '.repeat(l.depth)}${l.name}`,
                l.departments,
                l.headcount,
                l.spend.toFixed(decimals),
                l.totalSpend.toFixed(decimals),
                l.totalBudget.toFixed(decimals),
              ])
            }
            disabled={lines.length === 0}
          />
          {can('costcenter:create') && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('cost-centers', { new: '1' })}
              icon={<PlusIcon className="size-3.5" />}
            >
              New cost center
            </ButtonLink>
          )}
          <RefreshButton
            updatedAt={[
              centers.updatedAt,
              ...(can('department:view') ? [departments.updatedAt] : []),
              ...(can('employee:view') ? [employees.updatedAt] : []),
              ...(can('expense:view') ? [expenses.updatedAt] : []),
            ]}
            loading={
              centers.loading || departments.loading || employees.loading || expenses.loading
            }
            onClick={() => {
              centers.reload();
              departments.reload();
              employees.reload();
              expenses.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        <PeriodControls period={period} withCompare={false} />

        {loading ? (
          <KpiStripSkeleton count={4} />
        ) : centers.error && !centers.data ? null : (
          <KpiRow
            label="Cost center spend"
            busy={centers.loading || departments.loading || employees.loading || expenses.loading}
          >
            <StatTile
              icon={CircleDollarSignIcon}
              label="Attributed spend"
              value={money(report.total - report.unassigned)}
              hint={rangeTitle(from, to)}
            />
            <StatTile
              icon={HelpCircleIcon}
              label="Not attributed"
              value={money(report.unassigned)}
              hint={`${countOf(report.unassignedCount, 'expense')} without a mapped department`}
              tone={report.unassigned > 0 ? 'warn' : 'neutral'}
              to={financePath('expenses')}
            />
            <StatTile
              icon={BuildingIcon}
              label="Department budgets"
              value={money(budgetTotal)}
              hint="Summed over mapped departments"
            />
            <StatTile
              icon={NetworkIcon}
              label="Cost centers"
              value={formatCount(report.lines.length)}
              to={financePath('cost-centers')}
            />
          </KpiRow>
        )}

        {missing.length > 0 && (
          <p role="status" className={cn(chromeText.xs, 'm-0 flex items-center gap-1.5 text-warn')}>
            <AlertTriangleIcon aria-hidden="true" className="size-3.5" />
            Without access to {formatList(missing)}, spend cannot be traced to cost centers fully.
          </p>
        )}

        {expensesUnread > 0 && (
          <p role="status" className={cn(chromeText.xs, 'm-0 flex items-center gap-1.5 text-warn')}>
            <AlertTriangleIcon aria-hidden="true" className="size-3.5" />
            {showingOf(expensesRead, expensesRead + expensesUnread, 'expense')}, the newest first.
            Pick a shorter period to count them all.
          </p>
        )}

        {centers.error && !centers.data ? (
          <LoadFailed
            title="Could not load the cost centers"
            error={centers.error}
            onRetry={centers.reload}
          />
        ) : (
          <ErpSection
            title="Cost centers"
            count={centers.data ? lines.length : undefined}
            landmark
            resetKeys={[from, to]}
            actions={
              <ErpSwitch
                checked={activeOnly}
                onChange={setActiveOnly}
                label="Only with spend or budget"
              />
            }
          >
            {loading ? (
              <PanelSkeleton label="Loading the cost centers" lines={5} />
            ) : lines.length === 0 && report.lines.length > 0 ? (
              <NoMatches
                bare
                title="No cost center has spend or a budget"
                hint="Turn off “Only with spend or budget” to see every cost center."
                onClear={() => setActiveOnly(false)}
                clearLabel="Show every cost center"
              />
            ) : lines.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<NetworkIcon />}
                title="No cost centers yet"
                hint="Add cost centers, then set each department’s cost center to its code."
                action={
                  can('costcenter:create') ? (
                    <ButtonLink
                      size="sm"
                      variant="primary"
                      to={financePath('cost-centers', { new: '1' })}
                    >
                      New cost center
                    </ButtonLink>
                  ) : undefined
                }
              />
            ) : (
              <div className="overflow-x-auto">
                <table aria-label="Spend by cost center" className="w-full min-w-[40rem]">
                  <thead>
                    <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                      <th scope="col" className={HEAD_CELL}>
                        Cost center
                      </th>
                      <th scope="col" className={NUM_HEAD}>
                        Departments
                      </th>
                      <th scope="col" className={NUM_HEAD}>
                        <UsersIcon aria-hidden="true" className="me-1 inline size-3" />
                        People
                      </th>
                      <th scope="col" className={NUM_HEAD}>
                        Spend
                      </th>
                      <th scope="col" className={cn(HEAD_CELL, 'w-44')}>
                        Against budget
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {lines.map((line) => {
                      const used = line.totalBudget > 0 ? line.totalSpend / line.totalBudget : null;
                      return (
                        <tr
                          key={line.id}
                          className={cn(
                            chromeText.sm,
                            'border-b border-edge last:border-0',
                            !line.active && 'opacity-60',
                          )}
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
                            {!line.active && (
                              <Chip tone="muted" className="ms-1.5">
                                Inactive
                              </Chip>
                            )}
                          </th>
                          <td className={cn(CELL, 'erp-num text-ink2')}>
                            {formatCount(line.departments)}
                          </td>
                          <td className={cn(CELL, 'erp-num text-ink2')}>
                            {formatCount(line.headcount)}
                          </td>
                          <td className={cn(CELL, 'erp-num')}>
                            <span className="font-medium text-ink">{money(line.totalSpend)}</span>
                            {line.totalSpend !== line.spend && (
                              <span className={cn(chromeText.tight, 'block text-ink3')}>
                                {money(line.spend)} its own
                              </span>
                            )}
                          </td>
                          <td className={CELL}>
                            {used === null ? (
                              <span className={cn(chromeText.xs, 'text-ink3')}>No budget</span>
                            ) : (
                              <span className="flex flex-col gap-0.5">
                                <Meter
                                  value={Math.min(used, 1)}
                                  max={1}
                                  tone={used > 1 ? 'bad' : used > 0.9 ? 'warn' : 'accent'}
                                  height={5}
                                  label={`${line.name}: ${formatPercent(used * 100, 0)} of ${money(line.totalBudget)}`}
                                />
                                <span
                                  className={cn(
                                    chromeText.tight,
                                    'tabular-nums',
                                    used > 1 ? 'text-bad' : 'text-ink3',
                                  )}
                                >
                                  {formatPercent(used * 100, 0)} of {money(line.totalBudget)}
                                </span>
                              </span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
            <p className={cn(chromeText.xs, 'm-0 border-t border-edge px-3 py-1.5 text-ink3')}>
              Postings carry no cost center: an expense counts toward the cost center its payer’s
              department names.
              {report.unmappedDepartments.length > 0 &&
                ` ${formatList(report.unmappedDepartments)} ${report.unmappedDepartments.length === 1 ? 'names a cost center that does' : 'name cost centers that do'} not exist.`}{' '}
              <Link
                to={erpModulePath('hr', 'departments')}
                className={cn(
                  focusRing,
                  'rounded font-medium text-[var(--eh-ink)] hover:underline',
                )}
              >
                Departments
              </Link>
            </p>
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
