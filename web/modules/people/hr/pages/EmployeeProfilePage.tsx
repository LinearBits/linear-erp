import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BanknoteIcon,
  CalendarCheckIcon,
  CalendarDaysIcon,
  GraduationCapIcon,
  NetworkIcon,
  PencilIcon,
  ScrollTextIcon,
  ShieldCheckIcon,
  StarIcon,
  UserRoundIcon,
} from 'lucide-react';
import { Field, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, formatQuantity, readTimeOf } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { RecordActions, RecordTab, useRecordTabs } from '@erp/components/RecordExtensions';
import { Segments } from '@erp/components/Segments';
import { EntitySmartButtons } from '@erp/components/SmartButtonsBar';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  KpiStrip,
  KpiStripSkeleton,
  SeeAll,
  LoadFailed as RefreshFailed,
} from '@erp/components/CommerceBlocks';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErasedNotice, isErased, PrivacyRequestLink } from '@erp/components/PersonPrivacy';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { EmployeeAccessActions } from '../components/profile/EmployeeAccessSheets';
import { useDepartments, usePatchParams, useStaff } from '../hooks/hooks';
import { profileLink, recordLink } from '../lib/links';
import { monthOf } from '../lib/attendance';
import { latestIssuedPayslip } from '../lib/payslips';
import { num, text } from '../lib/raw';
import { averageScore } from '../lib/selfService';
import {
  useProfileAttendance,
  useProfileBalances,
  useProfileChecklist,
  useProfileEmployee,
} from '../lib/profileData';
import {
  AttendanceSection,
  dayText,
  LeaveSection,
  PaySection,
  PerformanceSection,
  ProfileBanner,
  ProfileOverview,
  DocumentsSection,
  TrainingSection,
  useEnrollments,
  usePayslips,
  useReviews,
} from '../components/ProfileSections';

type Tab = 'overview' | 'leave' | 'attendance' | 'pay' | 'performance' | 'training' | 'documents';

/** The average review score, a dash without scores, or "…" while it loads (`undefined`). */
const reviewScore = (score: number | null | undefined) =>
  score === undefined ? '…' : score === null ? '—' : formatQuantity(score);

/** No `?id=`: pick someone to open. */
function PickEmployee() {
  const navigate = useNavigate();
  return (
    <ErpPage
      size="default"
      icon={UserRoundIcon}
      eyebrow="HR"
      title="Employee profile"
      description="One person in full: their job, leave, attendance, pay, reviews, and training."
    >
      <ErpSection
        title="Open an employee"
        collapsible={false}
        padded
        className="mx-auto max-w-lg"
        bodyClassName="flex flex-col gap-2"
      >
        <Field label="Employee">
          <RefPicker
            entity="Employee"
            name="employee"
            label="Employee"
            value=""
            onChange={(id) => {
              if (id) void navigate(profileLink(id));
            }}
            placeholder="Search by name or email"
          />
        </Field>
        <SeeAll to={erpModulePath('hr', 'me')}>Or open your own page</SeeAll>
      </ErpSection>
    </ErpPage>
  );
}

/**
 * `/erp/hr/profile?id=…` (linear-erp `UserDetails` and the employee grid's
 * drill-down): one employee across HR, payroll, performance, training and
 * benefits. Each tab reads the other modules' records by entity name, only
 * when that module is on and the viewer may see it.
 */
export default function EmployeeProfilePage() {
  const [rawId] = useQueryParam('id', '');
  const id = rawId.trim();
  if (!id) return <PickEmployee />;
  return <Profile key={id} id={id} />;
}

function Profile({ id }: { readonly id: string }) {
  const navigate = useNavigate();
  const can = useErpCan();
  const on = useBackendModuleOn();
  const currency = useErpCurrency();
  const today = localIsoDay();
  const [params, update] = usePatchParams();
  const [showEmpty, setShowEmpty] = useScreenPref<boolean>('emptyFields', true);
  const yearParam = params.get('year') ?? '';
  const year = /^[1-9]\d{3}$/.test(yearParam) ? Number(yearParam) : Number(today.slice(0, 4));
  const month = monthOf(params.get('month'), today);

  const employee = useProfileEmployee(id);
  const staff = useStaff();
  const departments = useDepartments();
  const record = employee.data;

  const show = {
    pay: on('payroll') && can('payslips:view'),
    reviews: on('performance') && can('performance_reviews:view'),
    goals: on('performance') && can('performance_goals:view'),
    training: on('training') && can('training_enrollments:view'),
    papers: can('employeedocument:approve'),
    benefits: on('benefits') && can('benefit_enrollments:view'),
  };
  const addedTabs = useRecordTabs('Employee');
  const tabs = useMemo(() => {
    const list: { value: Tab | string; label: string }[] = [
      { value: 'overview', label: 'Overview' },
      { value: 'leave', label: 'Leave' },
      { value: 'attendance', label: 'Attendance' },
    ];
    if (show.pay) list.push({ value: 'pay', label: 'Pay' });
    if (show.reviews || show.goals) list.push({ value: 'performance', label: 'Performance' });
    if (show.training) list.push({ value: 'training', label: 'Training' });
    list.push(...addedTabs);
    if (show.papers) list.push({ value: 'documents', label: 'Documents' });
    return list;
  }, [show.pay, show.reviews, show.goals, show.training, show.papers, addedTabs]);
  const current = tabs.find((t) => t.value === params.get('tab')) ?? tabs[0];
  const tab = current?.value ?? 'overview';

  // Headline figures (each read is shared with its tab).
  const balances = useProfileBalances(id, year);
  const attendance = useProfileAttendance(id, month);
  const payslips = usePayslips(id, show.pay);
  const reviews = useReviews(id, show.reviews);
  const enrollments = useEnrollments(id, show.training);
  const checklist = useProfileChecklist(id);

  const refresh = () => {
    employee.reload();
    balances.reload();
    attendance.reload();
    payslips.reload();
    reviews.reload();
    enrollments.reload();
    checklist.reload();
    staff.reload();
    departments.reload();
  };

  const people = useMemo(() => staff.data?.rows ?? [], [staff.data]);
  const name = record ? text(record['full_name']) || 'Employee' : 'Employee';
  const linkedUserId = record ? text(record['user_id']) : '';
  const departmentId = record ? text(record['department_id']) : '';
  const department = (departments.data ?? []).find((d) => d.id === departmentId);

  const leftDays = (balances.data ?? []).reduce((s, b) => s + b.left, 0);
  const usedDays = (balances.data ?? []).reduce((s, b) => s + b.used, 0);
  const monthIn = attendance.rows.filter((r) => ['present', 'late', 'half_day'].includes(r.status));
  const monthLate = new Set(attendance.rows.filter((r) => r.status === 'late').map((r) => r.day))
    .size;
  const checklistError = checklist.lastError ?? checklist.error;
  const staffError = staff.lastError ?? staff.error;
  const latestSlip = latestIssuedPayslip(payslips.data?.items ?? []);
  const reviewScores = (reviews.data?.items ?? []).map((r) =>
    r['overall_score'] === null || r['overall_score'] === undefined
      ? null
      : num(r['overall_score']),
  );
  const training = enrollments.data?.items ?? [];
  const trainingLive = training.filter((r) => r['status'] !== 'cancelled');
  const trainingDone = training.filter((r) => r['status'] === 'completed').length;
  usePageKeys(
    {
      r: { run: refresh, label: 'Refresh employee' },
      ...(can('employees:edit') && !isErased(record)
        ? {
            e: {
              run: () => void navigate(recordLink('employees', id)),
              label: 'Edit employee details',
            },
          }
        : {}),
    },
    Boolean(record),
  );

  return (
    <ErpPage
      size="default"
      icon={UserRoundIcon}
      eyebrow="Employee profile"
      title={record ? name : 'Employee'}
      description={
        record
          ? [text(record['job_title']), department?.name, text(record['employee_number'])]
              .filter(Boolean)
              .join(' · ') || undefined
          : undefined
      }
      actions={
        <>
          <ButtonLink
            to={`${erpModulePath('hr', 'org-chart')}?focus=${encodeURIComponent(id)}`}
            variant="quiet"
            icon={<NetworkIcon className="size-3.5" />}
          >
            Org chart
          </ButtonLink>
          {linkedUserId && can('users:view') && (
            <ButtonLink
              to={erpModulePath('access', `person/${encodeURIComponent(linkedUserId)}`)}
              variant="quiet"
              icon={<ShieldCheckIcon className="size-3.5" />}
            >
              Access &amp; roles
            </ButtonLink>
          )}
          {record && !isErased(record) && on('templates') && can('templates:view') && (
            <ButtonLink
              to={`${erpModulePath('templates', 'letters')}?employee=${encodeURIComponent(id)}`}
              variant="quiet"
              icon={<ScrollTextIcon className="size-3.5" />}
            >
              Write a letter
            </ButtonLink>
          )}
          <PrivacyRequestLink kind="employee" id={id} record={record} />
          {record && !isErased(record) && (
            <EmployeeAccessActions
              record={record}
              name={name}
              canSetPin={can('employees:edit')}
              canManageTill={can('pos:manage') && on('pos')}
              canLinkLogin={can('users:edit')}
              onChanged={employee.reload}
            />
          )}
          {record && <RecordActions entity="Employee" record={record} onChanged={refresh} />}
          {record && can('employees:edit') && !isErased(record) && (
            <ButtonLink
              to={recordLink('employees', id)}
              variant="quiet"
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit details
            </ButtonLink>
          )}
          <RefreshButton
            loading={employee.loading}
            onClick={refresh}
            updatedAt={[
              employee.updatedAt,
              ...[
                balances,
                attendance,
                checklist,
                staff,
                departments,
                payslips,
                reviews,
                enrollments,
              ].map(readTimeOf),
            ]}
          />
        </>
      }
    >
      {employee.error && !record ? (
        <RecordLoadFailed
          noun="employee"
          record={employee}
          back={{ to: erpModulePath('hr', 'employees'), label: 'All employees' }}
        />
      ) : !record ? (
        <ErpStack role="status" aria-label="Loading the employee">
          <Skeleton className="h-16 w-full" />
          <KpiStripSkeleton count={5} />
          <Skeleton className="h-48 w-full" />
        </ErpStack>
      ) : (
        <ErpStack>
          {employee.data && employee.lastError && (
            <RefreshFailed
              quiet
              what="this employee"
              error={employee.lastError}
              onRetry={employee.reload}
            />
          )}
          <ArchivedRibbon record={record} statusField="employment_status" />
          <ErasedNotice record={record} />
          {staffError && (
            <RefreshFailed
              quiet
              what="the reporting line"
              error={staffError}
              onRetry={staff.reload}
            />
          )}
          {departments.error && (
            <RefreshFailed
              quiet
              what="departments"
              error={departments.error}
              onRetry={departments.reload}
            />
          )}
          <RecordAutomationBar entity="Employee" recordId={id} recordLabel={name} record={record} />
          <ProfileBanner
            record={record}
            name={name}
            today={today}
            canCloseAccess={can('employees:edit')}
            canSettle={can('payroll_runs:view')}
            onChanged={refresh}
          />
          <EntitySmartButtons entity="Employee" id={id} />

          <KpiStrip
            label="At a glance"
            busy={[balances, attendance, payslips, reviews, enrollments].some((r) => r.loading)}
          >
            <StatTile
              label="Leave left"
              value={balances.data ? `${formatQuantity(leftDays)} d` : balances.error ? '—' : '…'}
              hint={
                balances.data
                  ? `${formatQuantity(usedDays)} used in ${year}`
                  : balances.error
                    ? 'Unavailable'
                    : undefined
              }
              icon={CalendarDaysIcon}
              to={`${profileLink(id)}&tab=leave&year=${year}`}
            />
            <StatTile
              label={month === today.slice(0, 7) ? 'In this month' : `In ${month}`}
              value={
                attendance.data
                  ? `${attendance.truncated ? '≥' : ''}${formatCount(new Set(monthIn.map((r) => r.day)).size)} d`
                  : attendance.error
                    ? '—'
                    : '…'
              }
              hint={
                attendance.error
                  ? 'Unavailable'
                  : monthLate
                    ? `${formatCount(monthLate)} late`
                    : 'Clocked days'
              }
              tone={monthLate ? 'warn' : 'neutral'}
              icon={CalendarCheckIcon}
              to={`${profileLink(id)}&tab=attendance&month=${month}`}
            />
            {show.pay && (
              <StatTile
                label="Last net pay"
                value={
                  latestSlip
                    ? formatMoney(
                        num(latestSlip['net_pay']),
                        text(latestSlip['currency']) || currency,
                      )
                    : payslips.data
                      ? '—'
                      : payslips.error
                        ? '—'
                        : '…'
                }
                hint={
                  latestSlip
                    ? dayText(latestSlip['period_end'])
                    : payslips.data
                      ? 'No payslips issued yet'
                      : payslips.error
                        ? 'Unavailable'
                        : undefined
                }
                icon={BanknoteIcon}
                to={`${profileLink(id)}&tab=pay`}
              />
            )}
            {show.reviews && (
              <StatTile
                label="Review score"
                value={reviewScore(
                  reviews.data ? averageScore(reviewScores) : reviews.error ? null : undefined,
                )}
                hint={
                  reviews.data
                    ? `${countOf(reviewScores.filter((score) => score !== null).length, 'scored review')} · out of 5`
                    : reviews.error
                      ? 'Unavailable'
                      : undefined
                }
                icon={StarIcon}
                to={`${profileLink(id)}&tab=performance`}
              />
            )}
            {show.training && (
              <StatTile
                label="Training"
                value={
                  enrollments.data
                    ? `${formatCount(trainingDone)} / ${formatCount(trainingLive.length)}`
                    : enrollments.error
                      ? '—'
                      : '…'
                }
                hint={
                  enrollments.error
                    ? 'Unavailable'
                    : enrollments.data && enrollments.data.total > training.length
                      ? 'Courses completed · partial list'
                      : 'Courses completed'
                }
                icon={GraduationCapIcon}
                to={`${profileLink(id)}&tab=training`}
              />
            )}
          </KpiStrip>

          <ErpToolbar
            label="Profile view"
            sticky
            stickyFrom="lg"
            start={
              <Segments
                label="Profile sections"
                value={tab}
                onChange={(next) =>
                  update({ tab: next === 'overview' ? null : next }, { push: true })
                }
                options={tabs}
              />
            }
            end={
              <>
                {tab === 'overview' && (
                  <ErpSwitch label="Empty fields" checked={showEmpty} onChange={setShowEmpty} />
                )}
                {can('employees:view') && (
                  <div className="w-full sm:w-56">
                    <RefPicker
                      entity="Employee"
                      name="switchEmployee"
                      label="Switch employee"
                      value=""
                      placeholder="Switch employee"
                      onChange={(next) => {
                        if (next && next !== id)
                          update(
                            { id: next, tab: tab === 'overview' ? null : tab },
                            { push: true },
                          );
                      }}
                    />
                  </div>
                )}
              </>
            }
          />

          <PanelBoundary
            what={`the ${(current?.label ?? 'Overview').toLowerCase()} tab`}
            resetKeys={[tab]}
          >
            {tab === 'overview' && (
              <ProfileOverview
                id={id}
                record={record}
                department={department}
                people={people}
                staffIncomplete={!staff.data || Boolean(staff.data.truncated)}
                checklist={checklist.data}
                checklistError={checklistError}
                retryChecklist={checklist.reload}
                currency={currency}
                showBenefits={show.benefits}
                showEmpty={showEmpty}
              />
            )}

            {tab === 'leave' && (
              <LeaveSection
                employeeId={id}
                year={year}
                onYear={(next) =>
                  update({ year: next === null ? null : String(next) }, { push: true })
                }
                canRequest={can('employees:edit')}
              />
            )}
            {tab === 'attendance' && (
              <AttendanceSection
                employeeId={id}
                month={month}
                onMonth={(next) => update({ month: next }, { push: true })}
              />
            )}
            {tab === 'pay' && <PaySection employeeId={id} currency={currency} />}
            {tab === 'performance' && (
              <PerformanceSection
                employeeId={id}
                showReviews={show.reviews}
                showGoals={show.goals}
              />
            )}
            {tab === 'training' && <TrainingSection employeeId={id} />}
            <RecordTab entity="Employee" record={record} tab={tab} onChanged={refresh} />
            {tab === 'documents' && <DocumentsSection employeeId={id} />}
          </PanelBoundary>
        </ErpStack>
      )}
    </ErpPage>
  );
}
