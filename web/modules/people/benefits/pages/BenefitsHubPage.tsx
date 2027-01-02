import { useMemo, useState } from 'react';
import {
  Building2Icon,
  HeartHandshakeIcon,
  ShieldCheckIcon,
  UserRoundIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { localIsoDay } from '@erp/kit/days';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { StatTile } from '@erp/components/charts/StatParts';
import { LoadFailed as CompactLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpStack, ErpSwitch, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import {
  ENROLLMENT_FIELDS,
  PLAN_FIELDS,
  summarizeBenefits,
  toEnrollment,
  toPlan,
  type Enrollment,
  type Plan,
} from '../lib/benefitsHub';
import { enrollmentsPath, plansPath } from '../lib/paths';
import { EnrollmentMix } from '../components/EnrollmentMix';
import { EnrollmentReview } from '../components/EnrollmentReview';
import { PlanCostTable } from '../components/PlanCostTable';

/**
 * `/erp/benefits`: who is covered by which plan and what coverage costs each
 * month, per plan and per covered employee. Payroll prorates these monthly
 * amounts to each pay period.
 */
export default function BenefitsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const canEnrollments = can('benefit_enrollments:view');
  const [includeScheduled, setIncludeScheduled] = useState(false);
  const today = localIsoDay();

  const plans = useReviewResource('entity:BenefitPlan:benefits-hub', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('BenefitPlan', { page, size, sort: 'name', fields: PLAN_FIELDS, signal }),
      { maxPages: 2 },
    ),
  );
  const enrollments = useReviewResource(
    canEnrollments ? 'entity:BenefitEnrollment:benefits-hub-active' : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('BenefitEnrollment', {
            page,
            size,
            sort: '-enrollment_date',
            fields: ENROLLMENT_FIELDS,
            filter: { status: 'active' },
            signal,
          }),
        { maxPages: 10 },
      ),
  );

  const planRows = useMemo(
    () => (plans.data?.items ?? []).map(toPlan).filter((p): p is Plan => p !== null),
    [plans.data],
  );
  const enrollmentRows = useMemo(
    () =>
      (enrollments.data?.items ?? []).map(toEnrollment).filter((e): e is Enrollment => e !== null),
    [enrollments.data],
  );
  const summary = useMemo(
    () => summarizeBenefits(planRows, enrollmentRows, today, includeScheduled),
    [planRows, enrollmentRows, today, includeScheduled],
  );
  const activePlans = planRows.filter((p) => p.status === 'active').length;
  const ready = Boolean(plans.data) && (!canEnrollments || Boolean(enrollments.data));
  const refreshing = plans.loading || enrollments.loading;
  const enrollmentsFailed = Boolean(enrollments.error && !enrollments.data);
  const failure =
    plans.error && !plans.data
      ? {
          title: 'Plans could not load',
          error: plans.error,
          retry: () => {
            plans.reload();
            if (enrollmentsFailed) enrollments.reload();
          },
        }
      : enrollmentsFailed
        ? {
            title: 'Enrollments could not load',
            error: enrollments.error,
            retry: enrollments.reload,
          }
        : null;

  const reload = () => {
    plans.reload();
    enrollments.reload();
  };
  const staleError = failure
    ? null
    : (plans.lastError ?? plans.error ?? enrollments.lastError ?? enrollments.error);

  const costTable = (
    <PlanCostTable
      summary={summary}
      currency={currency}
      canEnrollments={canEnrollments}
      canCreatePlan={can('benefit_plans:create')}
      ready={ready}
      failed={Boolean(staleError)}
    />
  );

  return (
    <ErpPage
      size="large"
      icon={HeartHandshakeIcon}
      eyebrow="Benefits"
      title="Benefits hub"
      description="Who is covered by which plan, and what coverage costs each month per plan and per covered employee."
      actions={
        <RefreshButton
          loading={refreshing}
          onClick={reload}
          updatedAt={canEnrollments ? [plans.updatedAt, enrollments.updatedAt] : plans.updatedAt}
        />
      }
    >
      <ErpStack>
        {staleError && (
          <CompactLoadFailed quiet what="the latest figures" error={staleError} onRetry={reload} />
        )}
        {ready && canEnrollments && summary.scheduled > 0 && (
          <ErpToolbar
            label="Scheduled coverage"
            start={
              <span className={cn(chromeText.sm, 'text-ink')}>
                {countOf(summary.scheduled, 'scheduled start')}
              </span>
            }
            end={
              <ErpSwitch
                label="Include scheduled starts"
                checked={includeScheduled}
                onChange={setIncludeScheduled}
              />
            }
          />
        )}
        {failure ? (
          <LoadFailed title={failure.title} error={failure.error} onRetry={failure.retry} />
        ) : !ready ? (
          <KpiStripSkeleton count={canEnrollments ? 5 : 1} />
        ) : (
          <KpiRow label="Benefits at a glance" busy={refreshing}>
            <StatTile
              label="Active plans"
              value={formatCount(activePlans)}
              hint={`${formatCount(planRows.length)} in all`}
              icon={ShieldCheckIcon}
              to={`${plansPath}?status=active`}
            />
            {canEnrollments && (
              <>
                <StatTile
                  label={
                    includeScheduled && summary.scheduled
                      ? 'Current and scheduled'
                      : 'Active enrollments'
                  }
                  value={formatCount(summary.activeEnrollments)}
                  hint={`${countOf(summary.employees, 'employee')} ${includeScheduled && summary.scheduled ? 'in projection' : 'covered'}`}
                  icon={UsersIcon}
                  to={`${enrollmentsPath}?status=active`}
                />
                <StatTile
                  label={
                    includeScheduled && summary.scheduled
                      ? 'Projected monthly cost'
                      : 'Monthly cost'
                  }
                  value={money(summary.totalMonthly)}
                  hint="Employee and company share"
                  icon={WalletIcon}
                />
                <StatTile
                  label="Company pays / month"
                  value={money(summary.employerMonthly)}
                  hint={`Employees pay ${money(summary.employeeMonthly)}`}
                  icon={Building2Icon}
                />
                <StatTile
                  label="Cost per employee"
                  value={summary.costPerEmployee === null ? '—' : money(summary.costPerEmployee)}
                  hint={
                    summary.employerPerEmployee === null
                      ? 'Nobody covered yet'
                      : `Company share ${money(summary.employerPerEmployee)} / month`
                  }
                  icon={UserRoundIcon}
                />
              </>
            )}
          </KpiRow>
        )}
        {plans.data?.truncated && (
          <p role="status" className={cn(chromeText.xs, 'text-warn')}>
            {`Figures cover ${formatCount(plans.data.items.length)} of ${formatCount(plans.data.total)} plans.`}
          </p>
        )}
        {enrollments.data?.truncated && (
          <p role="status" className={cn(chromeText.xs, 'text-warn')}>
            {`Figures cover ${formatCount(enrollments.data.items.length)} of ${formatCount(enrollments.data.total)} active enrollments.`}
          </p>
        )}

        <ErpGrid as="nav" label="Benefits screens" min="18rem" fit>
          <HubLink
            to={plansPath}
            icon={ShieldCheckIcon}
            title="Plans"
            hint="Medical, retirement, and other plans"
            meta={plans.data ? formatCount(planRows.length) : undefined}
          />
          {canEnrollments && (
            <HubLink
              to={enrollmentsPath}
              icon={UsersIcon}
              title="Enrollments"
              hint="Who is covered, at what level"
              meta={enrollments.data ? formatCount(summary.activeEnrollments) : undefined}
            />
          )}
        </ErpGrid>

        {failure ? null : canEnrollments ? (
          <SplitView
            inspectorTitle="Enrollment mix"
            prefKey="enrollment-mix"
            width="clamp(16rem, 26vw, 22rem)"
            inspectorResetKeys={[summary]}
            inspector={
              <EnrollmentMix
                summary={summary}
                ready={ready}
                canEnroll={activePlans > 0 && can('benefit_enrollments:create')}
              />
            }
          >
            {costTable}
          </SplitView>
        ) : (
          costTable
        )}
        {canEnrollments && ready && enrollmentRows.length > 0 && (
          <EnrollmentReview
            enrollments={enrollmentRows}
            plans={planRows}
            today={today}
            currency={currency}
            canEnroll={activePlans > 0 && can('benefit_enrollments:create')}
            canNameEmployees={can('employees:view')}
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
