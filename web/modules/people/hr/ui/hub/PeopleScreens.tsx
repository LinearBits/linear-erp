import {
  Building2,
  CalendarCheck,
  CalendarClock,
  CalendarDays,
  CalendarX2Icon,
  CircleUser,
  ClipboardCheck,
  Network,
  Users,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { HubLink } from '@erp/components/HubParts';
import { OverviewLinks } from '@erp/components/OverviewLinks';

/** The hub's doors to every People screen; figures show once their reads land. */
export function PeopleScreens({
  staffCount,
  waiting,
  departmentCount,
}: {
  readonly staffCount: number | undefined;
  readonly waiting: number | undefined;
  readonly departmentCount: number | undefined;
}) {
  const can = useErpCan();
  return (
    <OverviewLinks label="People screens">
      <HubLink
        to={erpModulePath('hr', 'org-chart')}
        icon={Network}
        title="Org chart"
        hint="Reporting lines and departments"
      />
      <HubLink
        to={erpModulePath('hr', 'leave-calendar')}
        icon={CalendarDays}
        title="Leave calendar"
        hint="Who is out, week by week"
      />
      <HubLink
        to={erpModulePath('hr', 'onboarding')}
        icon={ClipboardCheck}
        title="Onboarding"
        hint="New hires and their checklists"
      />
      <HubLink
        to={erpModulePath('hr', 'employees')}
        icon={Users}
        title="Employees"
        hint="Every record, searchable"
        meta={staffCount === undefined ? undefined : formatCount(staffCount)}
      />
      {can('leave_requests:approve') && (
        <HubLink
          to={erpModulePath('hr', 'approvals')}
          icon={CalendarCheck}
          title="Leave approvals"
          hint="Decide leave with balances in view"
          meta={waiting === undefined ? undefined : formatCount(waiting)}
        />
      )}
      {can('employeedocument:approve') && (
        <HubLink
          to={erpModulePath('hr', 'expiring')}
          icon={CalendarX2Icon}
          title="Coming up"
          hint="Permits, contracts and training that run out"
        />
      )}
      <HubLink
        to={erpModulePath('hr', 'time-clock')}
        icon={CalendarClock}
        title="Time clock"
        hint="Clock in, and the month's attendance"
      />
      <HubLink
        to={erpModulePath('hr', 'teams')}
        icon={Building2}
        title="Teams"
        hint="Departments, managers, headcount"
        meta={departmentCount === undefined ? undefined : formatCount(departmentCount)}
      />
      <HubLink
        to={erpModulePath('hr', 'me')}
        icon={CircleUser}
        title="Me"
        hint="Your leave, pay, shifts, and training"
      />
    </OverviewLinks>
  );
}
