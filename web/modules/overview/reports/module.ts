import {
  BarChart3Icon,
  BookOpenTextIcon,
  CalendarClockIcon,
  Grid3x3Icon,
  LayoutDashboardIcon,
  ScrollTextIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * Reports (linear-erp `domains/reports`): the overview of headline reports
 * across sales, money owed, stock and payroll; the sales report behind
 * `/reports/dashboard` (`getSalesAnalytics`); the transactions report (the
 * hub's general-ledger tab, `getTransactionReport`); the pivot builder
 * (records grouped by one or two fields in the browser, as a table or bars,
 * saved per company in this browser, downloadable as CSV); the email schedules
 * (reports sent to chosen addresses at set times); and the audit trail with
 * each change's before and after.
 */
export default defineModule({
  id: 'reports',
  suite: 'analytics',
  title: 'Reports',
  description:
    'Headline reports, sales and ledger transactions over any range of company days, a pivot builder, reports by email on a schedule, and the audit trail of who changed what.',
  icon: BarChart3Icon,
  category: 'Overview',
  order: 10,
  backendModules: ['reports'],
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'reports:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/ReportsOverviewPage'),
    },
    {
      path: 'sales',
      title: 'Sales report',
      permission: 'reports:view',
      icon: BarChart3Icon,
      load: () => import('./pages/SalesReportPage'),
    },
    {
      path: 'transactions',
      title: 'Transactions',
      permission: 'journalentry:view',
      icon: BookOpenTextIcon,
      backendModules: ['accounting'],
      load: () => import('./pages/TransactionsReportPage'),
    },
    {
      path: 'pivot',
      title: 'Pivot builder',
      permission: 'reports:view',
      icon: Grid3x3Icon,
      load: () => import('./pages/PivotPage'),
    },
    {
      path: 'schedules',
      title: 'Email schedules',
      permission: 'reports:view',
      icon: CalendarClockIcon,
      load: () => import('./pages/SchedulesPage'),
    },
    {
      path: 'audit-log',
      title: 'Audit log',
      permission: 'audit_logs:view',
      icon: ScrollTextIcon,
      load: () => import('./pages/AuditLogPage'),
    },
  ],
});
