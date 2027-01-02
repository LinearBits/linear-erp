import { lazy } from 'react';
import { CalendarClockIcon, CalendarRangeIcon, TablePropertiesIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const YearSummaryPage = lazy(() => import('./YearSummaryPage'));
const PayrollRegisterPage = lazy(() => import('./PayrollRegisterPage'));
const LiabilityCalendarPage = lazy(() => import('./LiabilityCalendarPage'));

/** Consolidated payroll reporting: annual summary, register, and statutory liability calendar. */
export default function PayrollReportingHubPage() {
  return (
    <ErpTabbedPage
      title="Payroll reports"
      eyebrow="Payroll"
      description="Annual totals, pay run registers, and upcoming statutory tax liabilities in one workspace."
      icon={CalendarRangeIcon}
      tabsLabel="Payroll report views"
      tabs={[
        {
          id: 'year-summary',
          label: 'Year summary',
          icon: CalendarRangeIcon,
          permission: 'payroll_runs:view',
          render: () => <YearSummaryPage />,
        },
        {
          id: 'register',
          label: 'Payroll register',
          icon: TablePropertiesIcon,
          permission: 'payroll_runs:view',
          render: () => <PayrollRegisterPage />,
        },
        {
          id: 'liabilities',
          label: 'Liabilities due',
          icon: CalendarClockIcon,
          permission: 'payroll_runs:view',
          render: () => <LiabilityCalendarPage />,
        },
      ]}
    />
  );
}
