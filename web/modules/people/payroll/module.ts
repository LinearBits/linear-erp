import {
  BanknoteIcon,
  CalendarClockIcon,
  CalendarRangeIcon,
  PlayCircleIcon,
  ReceiptTextIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import {
  salaryAssignmentsSurface,
  salaryComponentsSurface,
  taxBracketsSurface,
} from './setupSurfaces';
import {
  leaveDaysSurface,
  liabilitiesSurface,
  payslipsSurface,
  remittancesSurface,
  runsSurface,
} from './surfaces';

/**
 * Payroll (linear-erp `domains/payroll`). Runs and payslips are written by
 * the payroll functions, so their tables are read-only: Run payroll
 * calculates a period, and a run's actions request approval, pay, or cancel it.
 */
export default defineModule({
  id: 'payroll',
  suite: 'people',
  title: 'Payroll',
  description: 'Pay runs, payslips, salary components, and income-tax bands.',
  icon: BanknoteIcon,
  category: 'People',
  order: 20,
  backendModules: ['payroll'],
  pages: [
    {
      path: 'run',
      title: 'Run payroll',
      permission: 'payroll_runs:view',
      icon: PlayCircleIcon,
      load: () => import('./pages/RunPayrollPage'),
    },
    {
      path: 'year-summary',
      title: 'Year summary',
      permission: 'payroll_runs:view',
      icon: CalendarRangeIcon,
      load: () => import('./pages/YearSummaryPage'),
    },
    {
      path: 'liability-calendar',
      title: 'Liabilities due',
      permission: 'payroll_runs:view',
      icon: CalendarClockIcon,
      load: () => import('./pages/LiabilityCalendarPage'),
    },
    {
      path: 'run-detail',
      title: 'Payroll run',
      permission: 'payroll_runs:view',
      icon: BanknoteIcon,
      nav: false,
      load: () => import('./pages/PayrollRunDetailPage'),
    },
    {
      path: 'payslip',
      title: 'Payslip',
      permission: 'payslips:view',
      icon: ReceiptTextIcon,
      nav: false,
      load: () => import('./pages/PayslipPage'),
    },
  ],
  entities: [
    runsSurface,
    payslipsSurface,
    salaryComponentsSurface,
    salaryAssignmentsSurface,
    taxBracketsSurface,
    liabilitiesSurface,
    remittancesSurface,
    leaveDaysSurface,
  ],
});
