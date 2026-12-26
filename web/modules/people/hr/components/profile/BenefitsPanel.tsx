import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { employeeListLink, recordLink } from '../../lib/links';
import { num, text } from '../../lib/raw';
import { BENEFIT_STATUS, optionOf } from '../../lib/statuses';
import { useEmployeeRecords, useNames } from '../../lib/profileData';

const BENEFIT_FIELDS = [
  'id',
  'benefit_plan_id',
  'coverage_level',
  'status',
  'employee_cost',
  'employer_cost',
  'enrollment_date',
];

/** The overview's Benefits panel: active plans and what they cost each month. */
export function BenefitsPanel({
  employeeId,
  currency,
}: {
  readonly employeeId: string;
  readonly currency: string | undefined;
}) {
  const enrollments = useEmployeeRecords(
    'BenefitEnrollment',
    employeeId,
    BENEFIT_FIELDS,
    '-enrollment_date',
    true,
    20,
  );
  const rows = (enrollments.data?.items ?? []).filter((r) => r['status'] === 'active');
  const plans = useNames(
    'BenefitPlan',
    rows.map((r) => text(r['benefit_plan_id'])),
    true,
  );
  const own = rows.reduce((s, r) => s + num(r['employee_cost']), 0);
  const employer = rows.reduce((s, r) => s + num(r['employer_cost']), 0);
  let body: ReactNode;
  if (enrollments.error && !enrollments.data)
    body = (
      <LoadFailed
        title="Could not load benefits."
        error={enrollments.error}
        onRetry={enrollments.reload}
        bare
      />
    );
  else if (!enrollments.data) body = <Skeleton className="h-16 w-full" />;
  else if (rows.length === 0)
    body = <p className={cn(chromeText.sm, 'text-ink3')}>No active benefits.</p>;
  else
    body = (
      <>
        <ul className="flex flex-col gap-1.5">
          {rows.map((r, i) => (
            <li key={String(r.id ?? i)} className="flex items-center gap-2">
              <Link
                to={recordLink('enrollments', r.id, 'benefits')}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'min-w-0 flex-1 truncate rounded text-ink hover:underline',
                )}
              >
                {text(plans.data?.get(text(r['benefit_plan_id']))?.['name']) || 'Benefit plan'}
              </Link>
              <StatusChip option={optionOf(BENEFIT_STATUS, r['status'])} />
            </li>
          ))}
        </ul>
        <p className={cn(chromeText.xs, 'mt-2 border-t border-edge pt-2 text-ink3 tabular-nums')}>
          {`${formatMoney(own, currency)} a month from pay · ${formatMoney(employer, currency)} from the company`}
        </p>
      </>
    );
  return (
    <ErpSection
      title="Benefits"
      description="Active plans and what they cost each month."
      count={enrollments.data ? rows.length : undefined}
      padded
      actions={
        <SeeAll to={employeeListLink('benefits', 'enrollments', employeeId, '&status=all')}>
          All
        </SeeAll>
      }
    >
      {body}
    </ErpSection>
  );
}
