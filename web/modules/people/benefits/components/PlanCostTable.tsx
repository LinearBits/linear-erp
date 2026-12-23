import { useMemo, useRef } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ShieldCheckIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { noMatchesEmpty } from '@erp/components/HubParts';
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
  const [showUnenrolled, setShowUnenrolled] = useScreenPref<boolean>('unenrolled-plans', true);
  const [sort, setSort] = useScreenPref<string>('plan-cost-sort', DEFAULT_PLAN_COST_SORT, {
    allowed: PLAN_COST_SORTS,
  });
  const money = (value: number) => formatMoney(value, currency);

  const rows = useMemo(() => {
    if (!canEnrollments) return [];
    const shown = showUnenrolled ? summary.plans : summary.plans.filter((row) => row.enrolled > 0);
    return sortRowsBy(shown, sort, PLAN_COST_READERS);
  }, [canEnrollments, showUnenrolled, summary.plans, sort]);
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
      ? summary.plans.length
      : summary.plans.filter((row) => row.enrolled > 0).length;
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
      header: 'Total / month',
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

  const totals: readonly (readonly [string, string])[] = [
    ['enrolled', formatCount(summary.activeEnrollments)],
    ['employee', money(summary.employeeMonthly)],
    ['employer', money(summary.employerMonthly)],
    ['total', money(summary.totalMonthly)],
    [
      'per',
      summary.activeEnrollments > 0 ? money(summary.totalMonthly / summary.activeEnrollments) : '—',
    ],
  ];

  return (
    <ErpSection
      title="Monthly cost by plan"
      icon={ShieldCheckIcon}
      landmark
      count={ready && canEnrollments ? rows.length : undefined}
      resetKeys={[rows]}
      description="Amounts are monthly. Payroll charges each enrollment’s own costs, prorated to the days of a pay period it covers."
      actions={
        canEnrollments && canHide ? (
          <ErpSwitch
            ref={switchRef}
            label="Unenrolled plans"
            checked={showUnenrolled}
            onChange={toggleUnenrolled}
          />
        ) : undefined
      }
    >
      <DataTable
        label="Monthly cost by plan"
        columns={columns}
        rows={rows}
        rowKey={(row) => row.plan.id}
        loading={!ready}
        failed={failed && canEnrollments && !hiddenAll}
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
              All plans
            </th>
            {totals.map(([key, value]) => (
              <td key={key} className="erp-num">
                {value}
              </td>
            ))}
          </tr>
        }
      />
    </ErpSection>
  );
}
