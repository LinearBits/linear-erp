import { useMemo, useState } from 'react';
import {
  CalendarPlusIcon,
  ClockIcon,
  CoffeeIcon,
  HourglassIcon,
  NetworkIcon,
  UserCheckIcon,
  UserPlusIcon,
  UsersIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { matchTerms } from '@erp/kit/termSearch';
import { Btn, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount, formatPercent, formatQuantity } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { MlInsightsPanel } from '@erp/components/charts/MlInsightsPanel';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { BreakdownList, StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { SeeAll, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { loadLeaveOverlapping, loadPendingLeave } from '../lib/data';
import { useDepartments, useLeaveTypeNames, useStaff } from '../hooks/hooks';
import { profileLink } from '../lib/links';
import {
  headcountByDepartment,
  hiresAround,
  returnDay,
  statusMix,
  type Person,
} from '../lib/people';
import { useStaffDates } from '../components/documents/useStaffDocuments';
import { ComingUpCard } from '../components/hub/ComingUpCard';
import { PeopleScreens } from '../components/hub/PeopleScreens';
import { ListSkeleton, PersonLine } from '../components/hub/PersonLine';

const HIRE_WINDOW_DAYS = 30;
const PENDING_SHOWN = 6;

const employeesLink = (
  <ButtonLink to={erpModulePath('hr', 'employees')} icon={<UsersIcon className="size-3.5" />}>
    Go to Employees
  </ButtonLink>
);

/** `/erp/hr`: headcount, who is out today, leave waiting for a decision, and new hires. */
export default function PeopleHubPage() {
  const today = localIsoDay();
  const currency = useErpCurrency();
  const staff = useStaff();
  const departments = useDepartments();
  const leaveTypes = useLeaveTypeNames();
  const outToday = useErpResource(`entity:LeaveRequest:hr-today:${today}`, (signal) =>
    loadLeaveOverlapping(today, today, ['approved'], signal),
  );
  const pending = useErpResource('entity:LeaveRequest:hr-pending', (signal) =>
    loadPendingLeave(PENDING_SHOWN, signal),
  );

  const checksPapers = useErpCan()('employeedocument:approve');
  const dates = useStaffDates(60, checksPapers);

  const people = useMemo(() => staff.data?.rows ?? [], [staff.data]);
  const byId = useMemo(() => new Map(people.map((p) => [p.id, p])), [people]);
  const nameOf = (id: string) => byId.get(id)?.name ?? 'Former employee';
  const typeOf = (id: string) => leaveTypes.data?.get(id) ?? 'Leave';

  const depts = useMemo(
    () => headcountByDepartment(people, departments.data ?? []),
    [people, departments.data],
  );
  const mix = useMemo(() => statusMix(people), [people]);
  const hires = useMemo(() => hiresAround(people, today, HIRE_WINDOW_DAYS), [people, today]);
  const [hireQuery, setHireQuery] = useState('');
  const [hirePeriod, setHirePeriod] = useState('');
  const [allHires, setAllHires] = useState(false);
  const candidates =
    hirePeriod === 'upcoming'
      ? hires.upcoming
      : hirePeriod === 'recent'
        ? hires.recent
        : [...hires.upcoming, ...hires.recent];
  const matchesHire = matchTerms(hireQuery);
  const filteredHires = candidates.filter((person) => matchesHire(person.name, person.title ?? ''));
  const hireList = allHires ? filteredHires : filteredHires.slice(0, 8);
  const unassigned = depts.find((d) => d.id === '')?.count ?? 0;
  const activeDepartments = (departments.data ?? []).filter((d) => d.active).length;
  const probation = people.filter((p) => p.status === 'probation').length;
  const away = outToday.data?.rows ?? [];
  const waiting = pending.data?.total ?? 0;

  const reload = () => {
    staff.reload();
    departments.reload();
    outToday.reload();
    pending.reload();
    leaveTypes.reload();
    dates.reload();
  };
  const loading = staff.loading || departments.loading || outToday.loading || pending.loading;
  const staffFailed = Boolean(staff.error && !staff.data);
  const shareOfStaff = (count: number) =>
    `${formatPercent((count / people.length) * 100, 0)} of staff`;

  return (
    <ErpPage
      size="default"
      icon={UsersIcon}
      eyebrow="HR"
      title="People hub"
      description="Who is on staff, who is out today, leave waiting for a decision, and the newest hires."
      actions={
        <>
          <ButtonLink
            to={erpModulePath('hr', 'request-leave')}
            icon={<CalendarPlusIcon className="size-3.5" />}
          >
            Request leave
          </ButtonLink>
          <RefreshButton
            loading={loading}
            onClick={reload}
            updatedAt={[
              staff.updatedAt,
              departments.updatedAt,
              outToday.updatedAt,
              pending.updatedAt,
            ]}
          />
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="HR quick actions"
          actions={
            [
              {
                id: 'employees',
                label: 'Employees',
                icon: UsersIcon,
                to: erpModulePath('hr', 'employees'),
                primary: true,
              },
              {
                id: 'approvals',
                label: 'Leave approvals',
                icon: UserCheckIcon,
                to: erpModulePath('hr', 'approvals'),
              },
              {
                id: 'calendar',
                label: 'Leave calendar',
                icon: CalendarPlusIcon,
                to: erpModulePath('hr', 'leave-calendar'),
              },
              {
                id: 'clock',
                label: 'Time clock',
                icon: ClockIcon,
                to: erpModulePath('hr', 'time-clock'),
              },
              {
                id: 'onboarding',
                label: 'Onboarding',
                icon: UserPlusIcon,
                to: erpModulePath('hr', 'onboarding'),
              },
              {
                id: 'org',
                label: 'Org chart',
                icon: NetworkIcon,
                to: erpModulePath('hr', 'org-chart'),
              },
              {
                id: 'till-staff',
                label: 'Till staff & PINs',
                icon: UsersIcon,
                to: erpModulePath('pos', 'staff'),
              },
            ] satisfies StudioQuickAction[]
          }
        />
        {staff.data && staff.lastError && (
          <RefreshFailed quiet what="staff" error={staff.lastError} onRetry={staff.reload} />
        )}
        {staffFailed ? (
          <LoadFailed title="Could not load staff." error={staff.error} onRetry={staff.reload} />
        ) : (
          <KpiRow label="People at a glance" busy={loading}>
            {staff.data ? (
              <>
                <StatTile
                  label="Headcount"
                  value={formatCount(people.length)}
                  hint={probation > 0 ? `${formatCount(probation)} on probation` : 'Current staff'}
                />
                <StatTile
                  label="New hires"
                  value={formatCount(hires.recent.length)}
                  hint={
                    hires.upcoming.length > 0
                      ? `${formatCount(hires.upcoming.length)} starting soon`
                      : `Last ${HIRE_WINDOW_DAYS} days`
                  }
                  tone={hires.recent.length > 0 ? 'good' : 'neutral'}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
            {outToday.data ? (
              <StatTile
                label="Out today"
                value={formatCount(away.length)}
                hint={people.length > 0 ? shareOfStaff(away.length) : 'On approved leave'}
              />
            ) : (
              <StatTileSkeleton />
            )}
            {pending.data ? (
              <StatTile
                label="Awaiting approval"
                value={formatCount(waiting)}
                hint={waiting > 0 ? 'Leave requests' : 'Nothing to decide'}
                tone={waiting > 0 ? 'warn' : 'neutral'}
              />
            ) : (
              <StatTileSkeleton />
            )}
            {departments.data && staff.data ? (
              <>
                <StatTile
                  label="Departments"
                  value={formatCount(activeDepartments)}
                  hint={
                    unassigned > 0
                      ? `${countOf(unassigned, 'person', 'people')} unassigned`
                      : 'Active'
                  }
                  tone={unassigned > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Largest team"
                  value={depts[0] ? formatCount(depts[0].count) : '—'}
                  hint={depts[0]?.name ?? 'No staff yet'}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {staff.data?.truncated && (
          <p role="status" className={cn(chromeText.xs, 'text-warn')}>
            {`Figures cover the first ${formatCount(staff.data.rows.length)} of ${formatCount(staff.data.total)} employees.`}
          </p>
        )}

        <PeopleScreens
          staffCount={staff.data ? people.length : undefined}
          waiting={pending.data ? waiting : undefined}
          departmentCount={departments.data ? activeDepartments : undefined}
        />

        <ErpColumns cols={3}>
          <ErpSection
            title="Out today"
            description="On approved leave today, and when each is back."
            count={outToday.data ? away.length : undefined}
            landmark
            padded
            actions={
              <span className={cn(chromeText.xs, 'text-ink3')}>{dayRangeLabel(today, today)}</span>
            }
          >
            {outToday.error && !outToday.data ? (
              <LoadFailed
                title="Could not load today’s leave."
                bare
                error={outToday.error}
                onRetry={outToday.reload}
              />
            ) : !outToday.data ? (
              <ListSkeleton />
            ) : away.length === 0 ? (
              <EmptyState
                icon={<CoffeeIcon />}
                title="Everyone is in"
                hint="Nobody is on approved leave today."
              />
            ) : (
              <ul className="flex flex-col">
                {away.map((leave) => (
                  <PersonLine
                    key={leave.id}
                    to={profileLink(leave.employeeId)}
                    name={nameOf(leave.employeeId)}
                    detail={`${typeOf(leave.typeId)} · back ${dayRangeLabel(returnDay(leave), returnDay(leave))}`}
                  />
                ))}
              </ul>
            )}
          </ErpSection>

          <ErpSection
            title="Waiting for a decision"
            description="Leave requests nobody has decided yet, soonest start first."
            count={pending.data ? waiting : undefined}
            landmark
            padded
            actions={
              waiting > 0 ? (
                <SeeAll to={`${erpModulePath('hr', 'leave-requests')}?status=pending`}>
                  {`All ${formatCount(waiting)}`}
                </SeeAll>
              ) : undefined
            }
          >
            {pending.error && !pending.data ? (
              <LoadFailed
                title="Could not load leave requests."
                bare
                error={pending.error}
                onRetry={pending.reload}
              />
            ) : !pending.data ? (
              <ListSkeleton />
            ) : pending.data.rows.length === 0 ? (
              <EmptyState
                icon={<HourglassIcon />}
                title="No leave to decide"
                hint="New requests show up here."
              />
            ) : (
              <ul className="flex flex-col">
                {pending.data.rows.map((leave) => (
                  <PersonLine
                    key={leave.id}
                    to={`${erpModulePath('hr', 'leave-requests')}?status=pending&record=${encodeURIComponent(leave.id)}`}
                    name={nameOf(leave.employeeId)}
                    detail={`${typeOf(leave.typeId)} · ${dayRangeLabel(leave.start, leave.end)}`}
                    aside={
                      <Chip tone="warn" icon={null} mono className="shrink-0">
                        {`${formatQuantity(leave.days)}d`}
                      </Chip>
                    }
                  />
                ))}
              </ul>
            )}
          </ErpSection>

          {checksPapers && <ComingUpCard dates={dates} />}

          {!staffFailed && (
            <ErpSection
              title="New and upcoming hires"
              description={`Hired in the last ${HIRE_WINDOW_DAYS} days, or starting soon.`}
              count={staff.data ? filteredHires.length : undefined}
              padded
            >
              {!staff.data ? (
                <ListSkeleton />
              ) : hires.recent.length + hires.upcoming.length === 0 ? (
                <EmptyState
                  icon={<UserPlusIcon />}
                  title="No recent hires"
                  hint={`People hired in the last ${HIRE_WINDOW_DAYS} days appear here.`}
                />
              ) : (
                <>
                  <div className="flex flex-wrap gap-2">
                    <SearchField
                      label="Find hires"
                      placeholder="Name or job title"
                      value={hireQuery}
                      onChange={setHireQuery}
                    />
                    <select
                      className={INPUT_CLS}
                      aria-label="Hire date period"
                      value={hirePeriod}
                      onChange={(event) => setHirePeriod(event.target.value)}
                    >
                      <option value="">Recent and upcoming</option>
                      <option value="upcoming">Upcoming</option>
                      <option value="recent">Recent</option>
                    </select>
                  </div>
                  {!hireList.length && <p role="status">No matching hires</p>}
                  <ul className="flex flex-col">
                    {hireList.map((person: Person) => {
                      const hired = person.hireDate ?? today;
                      const ahead = hired > today;
                      return (
                        <PersonLine
                          key={person.id}
                          to={profileLink(person.id)}
                          name={person.name}
                          detail={person.title || 'No job title'}
                          aside={
                            <Chip tone={ahead ? 'accent' : 'good'} icon={null} className="shrink-0">
                              {ahead
                                ? `Starts ${dayRangeLabel(hired, hired)}`
                                : dayRangeLabel(hired, hired)}
                            </Chip>
                          }
                        />
                      );
                    })}
                  </ul>
                  {filteredHires.length > 8 && (
                    <Btn size="sm" variant="quiet" onClick={() => setAllHires(!allHires)}>
                      {allHires ? 'Show first eight hires' : 'Show all matching hires'}
                    </Btn>
                  )}
                </>
              )}
            </ErpSection>
          )}

          {!staffFailed && (
            <ErpSection
              title="Headcount by department"
              description="Current staff per department, largest first."
              count={staff.data && departments.data ? depts.length : undefined}
              padded
              className="lg:col-span-2"
            >
              {departments.error && !departments.data ? (
                <LoadFailed
                  title="Could not load departments."
                  bare
                  error={departments.error}
                  onRetry={departments.reload}
                />
              ) : !staff.data || !departments.data ? (
                <ListSkeleton />
              ) : depts.length === 0 ? (
                <EmptyState
                  icon={<UsersIcon />}
                  title="No staff yet"
                  hint="Add employees to see your teams."
                  action={employeesLink}
                />
              ) : (
                <BreakdownList
                  label="Current staff per department"
                  rows={depts.slice(0, 10).map((d) => ({
                    key: d.id || 'none',
                    name: d.name,
                    value: formatCount(d.count),
                    share: people.length ? d.count / people.length : 0,
                  }))}
                />
              )}
            </ErpSection>
          )}

          {!staffFailed && (
            <ErpSection
              title="Employment status"
              description="Current staff by how they are employed."
              count={staff.data ? mix.length : undefined}
              padded
            >
              {!staff.data ? (
                <ListSkeleton />
              ) : mix.length === 0 ? (
                <EmptyState icon={<UsersIcon />} title="No staff yet" action={employeesLink} />
              ) : (
                <BreakdownList
                  label="Current staff by employment status"
                  tone="good"
                  rows={mix.map((m) => ({
                    key: m.status,
                    name: humanize(m.status),
                    value: formatCount(m.count),
                    share: people.length ? m.count / people.length : 0,
                  }))}
                />
              )}
            </ErpSection>
          )}
        </ErpColumns>

        <MlInsightsPanel title="People ML signals" taskPrefixes={['hr.', 'churn.', 'people.']} />
        <CustomWidgetsSection dashboardKey="hr" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
