import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { humanize, type ErpEntityField } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { readLabelsOnly, useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable } from '@erp/components/DataTable';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { COVERAGE_LABELS, type Enrollment, type Plan } from '../lib/benefitsHub';
import { enrollmentsPath } from '../lib/paths';

const EMPLOYEE: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

/** Review active records, including future starts, independently of the cost projection. */
export function EnrollmentReview({
  enrollments,
  plans,
  today,
  currency,
  canEnroll,
  canNameEmployees,
}: {
  readonly enrollments: readonly Enrollment[];
  readonly plans: readonly Plan[];
  readonly today: string;
  readonly currency: string | undefined;
  readonly canEnroll: boolean;
  readonly canNameEmployees: boolean;
}) {
  const [query, setQuery] = useState('');
  const [coverage, setCoverage] = useState('');
  const [timing, setTiming] = useState('');
  const planById = useMemo(() => new Map(plans.map((plan) => [plan.id, plan])), [plans]);
  const people = useMemo(
    () => (canNameEmployees ? enrollments.map((row) => ({ employee_id: row.employeeId })) : []),
    [canNameEmployees, enrollments],
  );
  const labels = useRefLabels(EMPLOYEE, people);
  const names = useMemo(() => readLabelsOnly(labels), [labels]);
  const matches = matchTerms(query);
  const decimals = currencyMinorUnits(currency);
  const rows = enrollments.flatMap((entry) => {
    const plan = planById.get(entry.planId);
    const name = canNameEmployees ? (names.get(entry.employeeId) ?? '') : '';
    const scheduled = Boolean(entry.start && entry.start > today);
    if (entry.status !== 'active' || (coverage && coverage !== entry.coverage)) return [];
    if (timing && timing !== (scheduled ? 'scheduled' : 'current')) return [];
    if (!matches(name, plan?.name ?? '', plan?.code ?? '')) return [];
    const employee = entry.employeeCost ?? plan?.employeeCost;
    const company = entry.employerCost ?? plan?.employerCost;
    return [
      {
        id: entry.id,
        name,
        plan: plan?.name ?? '',
        coverage: COVERAGE_LABELS[entry.coverage] ?? humanize(entry.coverage),
        start: entry.start ?? '',
        timing: scheduled ? 'Scheduled' : 'Current',
        monthly: employee === undefined || company === undefined ? null : employee + company,
      },
    ];
  });

  return (
    <ErpSection
      title="Enrollment review"
      defaultCollapsed
      count={rows.length}
      description="Current coverage and scheduled starts. Open an enrollment to review its details."
      actions={
        canEnroll ? (
          <ButtonLink to={`${enrollmentsPath}?new=1`} size="xs">
            New enrollment
          </ButtonLink>
        ) : undefined
      }
    >
      <ErpToolbar
        label="Filter enrollments"
        start={
          <>
            <SearchField
              label="Find enrollments"
              placeholder={canNameEmployees ? 'Employee or plan' : 'Plan name or code'}
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="w-full max-w-xs"
            />
            <select
              className={cn(INPUT_CLS, 'erp-select w-auto')}
              aria-label="Coverage level"
              value={coverage}
              onChange={(event) => setCoverage(event.target.value)}
            >
              <option value="">All coverage levels</option>
              {Object.entries(COVERAGE_LABELS).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
            <select
              className={cn(INPUT_CLS, 'erp-select w-auto')}
              aria-label="Enrollment timing"
              value={timing}
              onChange={(event) => setTiming(event.target.value)}
            >
              <option value="">All starts</option>
              <option value="current">Current</option>
              <option value="scheduled">Scheduled</option>
            </select>
          </>
        }
        end={
          <ReportCsvButton
            title={`Benefit enrollments ${today}`}
            accessibleLabel="Download visible enrollments as CSV"
            disabled={rows.length === 0}
            header={[
              'Employee',
              'Plan',
              'Coverage',
              'Starts',
              'Timing',
              'Currency',
              'Monthly cost',
            ]}
            rows={() =>
              rows.map((row) => [
                row.name,
                row.plan,
                row.coverage,
                row.start,
                row.timing,
                currency,
                row.monthly?.toFixed(decimals) ?? '',
              ])
            }
          />
        }
      />
      <DataTable
        label="Enrollment review"
        rows={rows}
        rowKey={(row) => row.id}
        columns={[
          {
            key: 'employee',
            header: 'Employee',
            render: (row) => (
              <Link
                className={cn(focusRing, 'text-accent hover:underline')}
                to={`${enrollmentsPath}?record=${encodeURIComponent(row.id)}`}
              >
                {row.name || 'Open enrollment'}
              </Link>
            ),
          },
          { key: 'plan', header: 'Plan', render: (row) => row.plan || '—' },
          { key: 'coverage', header: 'Coverage', render: (row) => row.coverage },
          {
            key: 'start',
            header: 'Starts',
            render: (row) => (row.start ? dayMediumLabel(row.start) : '—'),
          },
          { key: 'timing', header: 'Timing', render: (row) => row.timing },
          {
            key: 'cost',
            header: 'Monthly cost',
            align: 'right',
            render: (row) => (row.monthly === null ? '—' : formatMoney(row.monthly, currency)),
          },
        ]}
        empty={noMatchesEmpty({
          title: 'No matching enrollments',
          hint: 'Try another plan, coverage level or start date.',
          onClear: () => {
            setQuery('');
            setCoverage('');
            setTiming('');
          },
        })}
      />
    </ErpSection>
  );
}
