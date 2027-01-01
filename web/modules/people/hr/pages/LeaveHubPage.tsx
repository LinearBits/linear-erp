import { lazy } from 'react';
import { CalendarCheckIcon, CalendarDaysIcon, CalendarPlusIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const LeaveCalendarPage = lazy(() => import('./LeaveCalendarPage'));
const LeaveApprovalsPage = lazy(() => import('./LeaveApprovalsPage'));
const RequestLeavePage = lazy(() => import('./RequestLeavePage'));

/** Consolidated leave workspace: calendar, approvals, and self-service leave requests. */
export default function LeaveHubPage() {
  return (
    <ErpTabbedPage
      title="Leave"
      eyebrow="HR"
      description="View the team leave calendar, decide pending requests, or submit a new leave request."
      icon={CalendarDaysIcon}
      tabsLabel="Leave views"
      tabs={[
        {
          id: 'calendar',
          label: 'Calendar',
          icon: CalendarDaysIcon,
          permission: 'employees:view',
          render: () => <LeaveCalendarPage />,
        },
        {
          id: 'approvals',
          label: 'Approvals',
          icon: CalendarCheckIcon,
          permission: 'leave_requests:approve',
          render: () => <LeaveApprovalsPage />,
        },
        {
          id: 'request',
          label: 'Request leave',
          icon: CalendarPlusIcon,
          render: () => <RequestLeavePage />,
        },
      ]}
    />
  );
}
