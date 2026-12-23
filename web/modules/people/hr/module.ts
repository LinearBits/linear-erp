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
import { employeeDocumentsSurface, employmentContractsSurface } from './documentSurfaces';
import {
  leaveAdjustmentsSurface,
  leaveBalancesSurface,
  leaveRequestsSurface,
  leaveTypesSurface,
} from './leaveSurfaces';
import {
  attendanceSurface,
  departmentsSurface,
  employeesSurface,
  holidaysSurface,
  timeLogsSurface,
} from './staffSurfaces';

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
      permission: 'employees:view',
      icon: NetworkIcon,
      load: () => import('./pages/OrgChartPage'),
    },
    {
      path: 'leave-calendar',
      title: 'Leave calendar',
      permission: 'employees:view',
      icon: CalendarDaysIcon,
      load: () => import('./pages/LeaveCalendarPage'),
    },
    {
      path: 'onboarding',
      title: 'Onboarding',
      permission: 'employees:view',
      icon: ClipboardCheckIcon,
      load: () => import('./pages/OnboardingPage'),
    },
    {
      path: 'request-leave',
      title: 'Request leave',
      icon: CalendarPlusIcon,
      load: () => import('./pages/RequestLeavePage'),
    },
    {
      // Self-service: every read is a getMy* function scoped to the caller's own record.
      path: 'me',
      title: 'Me',
      icon: CircleUserIcon,
      load: () => import('./pages/MePage'),
    },
    {
      path: 'approvals',
      title: 'Leave approvals',
      permission: 'leave_requests:approve',
      icon: CalendarCheckIcon,
      load: () => import('./pages/LeaveApprovalsPage'),
    },
    {
      path: 'time-clock',
      title: 'Time clock',
      permission: 'employees:view',
      icon: CalendarClockIcon,
      load: () => import('./pages/AttendancePage'),
    },
    {
      path: 'teams',
      title: 'Teams',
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
      permission: 'employeedocument:approve',
      icon: CalendarX2Icon,
      load: () => import('./pages/StaffDatesPage'),
    },
    {
      path: 'settings',
      title: 'HR settings',
      permission: 'employees:view',
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/HrSettingsPage'),
    },
  ],
  entities: [
    employeesSurface,
    departmentsSurface,
    employeeDocumentsSurface,
    employmentContractsSurface,
    leaveRequestsSurface,
    leaveBalancesSurface,
    leaveAdjustmentsSurface,
    timeLogsSurface,
    leaveTypesSurface,
    attendanceSurface,
    holidaysSurface,
  ],
});
