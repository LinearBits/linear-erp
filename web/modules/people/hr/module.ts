import {
  Building2Icon,
  CalendarCheckIcon,
  CalendarClockIcon,
  CalendarDaysIcon,
  CalendarPlusIcon,
  CalendarX2Icon,
  CircleUserIcon,
  ClipboardCheckIcon,
  NetworkIcon,
  SlidersHorizontalIcon,
  UserRoundIcon,
  UsersIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import { employeeDocumentsSurface, employmentContractsSurface } from './surfaces/documentSurfaces';
import {
  leaveAdjustmentsSurface,
  leaveBalancesSurface,
  leaveRequestsSurface,
  leaveTypesSurface,
} from './surfaces/leaveSurfaces';
import {
  attendanceSurface,
  departmentsSurface,
  employeesSurface,
  holidaysSurface,
  timeLogsSurface,
} from './surfaces/staffSurfaces';

/**
 * HR (linear-erp `domains/hr`, the People hub): staff, departments, leave,
 * attendance and public holidays. Leave moves only through the leave
 * functions: requested on Request leave, decided by the request's actions.
 */
export default defineModule({
  id: 'hr',
  suite: 'people',
  title: 'HR',
  description: 'Employees, departments, leave, attendance, and public holidays.',
  icon: UsersIcon,
  category: 'People',
  order: 10,
  backendModules: ['hr'],
  pages: [
    {
      path: '',
      title: 'People hub',
      permission: 'employees:view',
      icon: UsersIcon,
      load: () => import('./pages/PeopleHubPage'),
    },
    {
      path: 'org-chart',
      title: 'Org chart',
      group: 'Directory',
      permission: 'employees:view',
      icon: NetworkIcon,
      load: () => import('./pages/OrgChartPage'),
    },
    {
      path: 'leave-calendar',
      title: 'Leave calendar',
      group: 'Time & Leave',
      permission: 'employees:view',
      icon: CalendarDaysIcon,
      load: () => import('./pages/LeaveCalendarPage'),
    },
    {
      path: 'onboarding',
      title: 'Onboarding',
      group: 'Directory',
      permission: 'employees:view',
      icon: ClipboardCheckIcon,
      load: () => import('./pages/OnboardingPage'),
    },
    {
      path: 'request-leave',
      title: 'Request leave',
      group: 'Self-service',
      icon: CalendarPlusIcon,
      load: () => import('./pages/RequestLeavePage'),
    },
    {
      // Self-service: every read is a getMy* function scoped to the caller's own record.
      path: 'me',
      title: 'Me',
      group: 'Self-service',
      icon: CircleUserIcon,
      load: () => import('./pages/MePage'),
    },
    {
      path: 'approvals',
      title: 'Leave approvals',
      group: 'Time & Leave',
      permission: 'leave_requests:approve',
      icon: CalendarCheckIcon,
      load: () => import('./pages/LeaveApprovalsPage'),
    },
    {
      path: 'time-clock',
      title: 'Time clock',
      group: 'Time & Leave',
      permission: 'employees:view',
      icon: CalendarClockIcon,
      load: () => import('./pages/AttendancePage'),
    },
    {
      path: 'teams',
      title: 'Teams',
      group: 'Directory',
      permission: 'employees:view',
      icon: Building2Icon,
      load: () => import('./pages/TeamsPage'),
    },
    {
      path: 'profile',
      title: 'Employee profile',
      permission: 'employees:view',
      icon: UserRoundIcon,
      nav: false,
      load: () => import('./pages/EmployeeProfilePage'),
    },
    {
      path: 'expiring',
      title: 'Coming up',
      group: 'Records',
      permission: 'employeedocument:approve',
      icon: CalendarX2Icon,
      load: () => import('./pages/StaffDatesPage'),
    },
    {
      path: 'settings',
      title: 'HR settings',
      group: 'Setup',
      permission: 'employees:view',
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/HrSettingsPage'),
    },
  ],
  entities: [
    { ...employeesSurface, group: 'Directory' },
    { ...departmentsSurface, group: 'Directory' },
    { ...employeeDocumentsSurface, group: 'Records' },
    { ...employmentContractsSurface, group: 'Records' },
    { ...leaveRequestsSurface, group: 'Time & Leave' },
    { ...leaveBalancesSurface, group: 'Time & Leave' },
    { ...leaveAdjustmentsSurface, group: 'Time & Leave' },
    { ...timeLogsSurface, group: 'Time & Leave' },
    { ...leaveTypesSurface, group: 'Setup' },
    { ...attendanceSurface, group: 'Time & Leave' },
    { ...holidaysSurface, group: 'Setup' },
  ],
});
