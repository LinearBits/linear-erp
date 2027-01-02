import { useMemo, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ShieldCheckIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf, currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { matchTerms } from '@erp/kit/termSearch';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  DEFAULT_PLAN_COST_SORT,
  PLAN_COST_READERS,
  PLAN_COST_SORTS,
  type BenefitsSummary,
  type PlanCost,
} from '../lib/benefitsHub';
import { planLink, plansPath } from '../lib/paths';

function planMeta(plan: PlanCost['plan']): string {
  return [
    plan.code,
    plan.provider,
    plan.preTax ? 'pre-tax' : '',
    plan.status !== 'active' ? humanize(plan.status) : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/**
 * What each plan costs a month across its active enrollments, with a totals
 * row. Plans nobody is enrolled in can be hidden, and any column sorts; both
 * choices are kept per screen. `j`/`k` move a row cursor and Enter opens the plan.
 */
export function PlanCostTable({
  summary,
  currency,
  canEnrollments,
  canCreatePlan,
  ready,
  failed,
}: {
  readonly summary: BenefitsSummary;
  readonly currency: string | undefined;
  readonly canEnrollments: boolean;
  readonly canCreatePlan: boolean;
  readonly ready: boolean;
  readonly failed: boolean;
}) {
  const navigate = useNavigate();
  const switchRef = useRef<HTMLButtonElement>(null);
  const [query, setQuery] = useState('');
  const [tax, setTax] = useState('');
  const [quarterly, setQuarterly] = useState(false);
  const [annual, setAnnual] = useScreenPref<boolean>('annual-projection', false);
  const [showUnenrolled, setShowUnenrolled] = useScreenPref<boolean>('unenrolled-plans', true);
  const [sort, setSort] = useScreenPref<string>('plan-cost-sort', DEFAULT_PLAN_COST_SORT, {
    allowed: PLAN_COST_SORTS,
  });
  const factor = annual ? 12 : quarterly ? 3 : 1;
  const period = annual ? 'year' : quarterly ? 'quarter' : 'month';
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value * factor, currency);

  const matchingPlans = useMemo(() => {
    if (!canEnrollments) return [];
    const matches = matchTerms(query);
    return summary.plans.filter(
      ({ plan }) =>
        (!tax || plan.preTax === (tax === 'pre-tax')) &&
        matches(plan.name, plan.code, plan.provider, humanize(plan.type)),
    );
  }, [canEnrollments, summary.plans, query, tax]);
  const rows = useMemo(() => {
    const shown = showUnenrolled ? matchingPlans : matchingPlans.filter((row) => row.enrolled > 0);
    return sortRowsBy(shown, sort, PLAN_COST_READERS);
  }, [showUnenrolled, matchingPlans, sort]);
  const searching = query.trim().length > 0 || Boolean(tax);
  const hiddenAll = !showUnenrolled && rows.length === 0 && summary.plans.length > 0;
  const canHide = !showUnenrolled || summary.plans.some((row) => row.enrolled === 0);
  const openPlan = (row: PlanCost) => void navigate(planLink(row.plan.id));
  const { activeKey } = useListCursor(rows, (row) => row.plan.id, {
    onOpen: openPlan,
    enabled: ready && rows.length > 0,
  });

  const toggleUnenrolled = (show: boolean) => {
    setShowUnenrolled(show);
    if (!ready) return;
    const listed = show
      ? matchingPlans.length
      : matchingPlans.filter((row) => row.enrolled > 0).length;
    announce(`${countOf(listed, 'plan')} listed`);
  };

  const columns: DataTableColumn<PlanCost>[] = [
    {
      key: 'plan',
      header: 'Plan',
      sortable: true,
      render: (row) => (
        <span className="flex min-w-0 flex-col">
          <Link
            to={planLink(row.plan.id)}
            className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
          >
            {row.plan.name}
          </Link>
          <span className={cn(chromeText.xs, 'truncate text-ink3')}>{planMeta(row.plan)}</span>
        </span>
      ),
    },
    {
      key: 'type',
      header: 'Type',
      sortable: true,
      render: (row) => (row.plan.type ? humanize(row.plan.type) : '—'),
    },
    {
      key: 'enrolled',
      header: 'Enrolled',
      align: 'right',
      sortable: true,
      render: (row) => formatCount(row.enrolled),
    },
    {
      key: 'employee',
      header: 'Employees pay',
      align: 'right',
      sortable: true,
      render: (row) => money(row.employeeMonthly),
    },
    {
      key: 'employer',
      header: 'Company pays',
      align: 'right',
      sortable: true,
      render: (row) => money(row.employerMonthly),
    },
    {
      key: 'total',
      header: `Total / ${period}`,
      align: 'right',
      sortable: true,
      render: (row) => <span className="font-medium text-ink">{money(row.totalMonthly)}</span>,
    },
    {
      key: 'per',
      header: 'Per enrollment',
      align: 'right',
      sortable: true,
      render: (row) => (row.enrolled > 0 ? money(row.totalMonthly / row.enrolled) : '—'),
    },
  ];

  const enrolled = rows.reduce((sum, row) => sum + row.enrolled, 0);
  const employee = rows.reduce((sum, row) => sum + row.employeeMonthly, 0);
  const employer = rows.reduce((sum, row) => sum + row.employerMonthly, 0);
  const total = employee + employer;
  const totals = [
    formatCount(enrolled),
    money(employee),
    money(employer),
    money(total),
    enrolled > 0 ? money(total / enrolled) : '—',
  ];
  const missing =
    summary.activeEnrollments - summary.plans.reduce((sum, row) => sum + row.enrolled, 0);
  const incomplete = missing > 0;
  const label = annual
    ? 'Annual projection by plan'
    : quarterly
      ? 'Quarterly projection by plan'
      : 'Monthly cost by plan';

  return (
    <ErpSection
      title={label}
      icon={ShieldCheckIcon}
      landmark
      count={ready && canEnrollments ? rows.length : undefined}
      resetKeys={[rows]}
      description={
        factor > 1
          ? `Projection uses monthly costs × ${factor}, assuming coverage stays the same.`
          : 'Amounts are monthly. Payroll charges each enrollment’s own costs, prorated to the days of a pay period it covers.'
      }
      actions={
        canEnrollments && ready ? (
          <div className="flex flex-wrap items-center gap-2">
            <SearchField
              label="Find benefit plans"
              placeholder="Plan, code or provider"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="max-w-56"
            />
            <select
              className={cn(INPUT_CLS, 'erp-select w-auto')}
              aria-label="Tax treatment"
              value={tax}
              onChange={(event) => setTax(event.target.value)}
            >
              <option value="">All tax treatments</option>
              <option value="pre-tax">Pre-tax</option>
              <option value="post-tax">After tax</option>
            </select>
            <ErpSwitch
              label="Quarterly projection"
              checked={quarterly && !annual}
              onChange={(value) => {
                setAnnual(false);
                setQuarterly(value);
              }}
            />
            <ErpSwitch
              label="Annual projection"
              checked={annual}
              onChange={(value) => {
                setQuarterly(false);
                setAnnual(value);
              }}
            />
            {canHide && (
              <ErpSwitch
                ref={switchRef}
                label="Unenrolled plans"
                checked={showUnenrolled}
                onChange={toggleUnenrolled}
              />
            )}
            <ReportCsvButton
              title={label}
              disabled={!rows.length}
              header={[
                'Plan',
                'Code',
                'Provider',
                'Enrolled',
                'Currency',
                'Employees pay',
                'Company pays',
                `Total / ${period}`,
              ]}
              rows={() =>
                rows.map(({ plan, enrolled, employeeMonthly, employerMonthly, totalMonthly }) => [
                  plan.name,
                  plan.code,
                  plan.provider,
                  enrolled,
                  currency,
                  (employeeMonthly * factor).toFixed(decimals),
                  (employerMonthly * factor).toFixed(decimals),
                  (totalMonthly * factor).toFixed(decimals),
                ])
              }
            />
          </div>
        ) : undefined
      }
    >
      {canEnrollments && ready && incomplete && (
        <p role="status" className={cn(chromeText.sm, 'px-3 py-2 text-warn')}>
          {countOf(missing, 'enrollment')} could not be matched to a loaded plan.
        </p>
      )}
      <DataTable
        label={label}
        columns={columns}
        rows={rows}
        rowKey={(row) => row.plan.id}
        loading={!ready}
        failed={failed && canEnrollments && !hiddenAll && !searching}
        sort={sort}
        onSort={(next) => setSort(next ?? DEFAULT_PLAN_COST_SORT)}
        onRowActivate={openPlan}
        activeKey={activeKey}
        empty={
          !canEnrollments
            ? {
                icon: <ShieldCheckIcon />,
                title: 'Enrollments are not visible to you',
                hint: 'Costs come from enrollments, which your role cannot read.',
              }
            : searching
              ? noMatchesEmpty({
                  title: 'No matching plans',
                  hint: 'Try another plan, code, provider or tax treatment.',
                  onClear: () => {
                    setQuery('');
                    setTax('');
                  },
                })
              : hiddenAll
                ? noMatchesEmpty({
                    icon: <ShieldCheckIcon />,
                    title: 'No plan has active enrollments',
                    hint: 'Turn on “Unenrolled plans” to list every plan.',
                    clearLabel: 'Show unenrolled plans',
                    onClear: () => toggleUnenrolled(true),
                    focusAfterClear: switchRef,
                  })
                : {
                    icon: <ShieldCheckIcon />,
                    title: 'No plans yet',
                    hint: 'Add a benefit plan and activate it to start enrolling employees.',
                    action: canCreatePlan ? (
                      <ButtonLink to={`${plansPath}?new=1`} variant="primary">
                        New plan
                      </ButtonLink>
                    ) : undefined,
                  }
        }
        footer={
          <tr>
            <th scope="row" className="text-start" colSpan={2}>
              {searching || incomplete ? 'Visible plans' : 'All plans'}
            </th>
            {totals.map((value, index) => (
              <td key={index} className="erp-num">
                {value}
              </td>
            ))}
          </tr>
        }
      />
    </ErpSection>
  );
}
