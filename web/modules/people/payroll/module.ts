import {
  BanknoteIcon,
  CalendarClockIcon,
  CalendarRangeIcon,
  ClockIcon,
  DoorOpenIcon,
  FileUpIcon,
  HandCoinsIcon,
  PlayCircleIcon,
  ReceiptTextIcon,
  TablePropertiesIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import { loansSurface } from './surfaces/loansSurface';
import { payItemsSurface } from './surfaces/payItemsSurface';
import { settlementsSurface } from './surfaces/settlementsSurface';
import {
  salaryAssignmentsSurface,
  salaryComponentsSurface,
  taxBracketsSurface,
} from './surfaces/setupSurfaces';
import {
  leaveDaysSurface,
  paidDaysSurface,
  paymentsSurface,
  liabilitiesSurface,
  payslipsSurface,
  remittancesSurface,
  runsSurface,
} from './lib/surfaces';

/**
 * Payroll (linear-erp `domains/payroll`). Runs and payslips are written by
 * the payroll functions, so their tables are read-only: Run payroll
 * calculates a period, and a run's actions request approval, pay, or cancel it.
 */
export default defineModule({
  id: 'payroll',
  suite: 'people',
  title: 'Payroll',
  description: 'Pay runs, payslips, one-off pay items, salary components, and income-tax bands.',
  icon: BanknoteIcon,
  category: 'People',
  order: 20,
  backendModules: ['payroll'],
  pages: [
    {
      path: 'run',
      title: 'Run payroll',
      group: 'Pay Runs',
      permission: 'payroll_runs:view',
      icon: PlayCircleIcon,
      load: () => import('./pages/RunPayrollPage'),
    },
    {
      path: 'import-pay-items',
      title: 'Import pay items',
      group: 'Pay Runs',
      permission: 'payroll_runs:create',
      icon: FileUpIcon,
      load: () => import('./pages/ImportPayItemsPage'),
    },
    {
      path: 'correct-hours',
      title: 'Correct paid hours',
      group: 'Pay Runs',
      permission: 'payroll_runs:create',
      icon: ClockIcon,
      load: () => import('./pages/CorrectHoursPage'),
    },
    {
      path: 'register',
      title: 'Payroll register',
      group: 'Reporting & Tax',
      permission: 'payroll_runs:view',
      icon: TablePropertiesIcon,
      load: () => import('./pages/PayrollRegisterPage'),
    },
    {
      path: 'final-settlement',
      title: 'Final settlement',
      group: 'Pay Runs',
      permission: 'payroll_runs:view',
      icon: DoorOpenIcon,
      load: () => import('./pages/FinalSettlementPage'),
    },
    {
      path: 'year-summary',
      title: 'Year summary',
      group: 'Reporting & Tax',
      permission: 'payroll_runs:view',
      icon: CalendarRangeIcon,
      load: () => import('./pages/YearSummaryPage'),
    },
    {
      path: 'liability-calendar',
      title: 'Liabilities due',
      group: 'Reporting & Tax',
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
    {
      path: 'loan',
      title: 'Advance or loan',
      permission: 'payroll_runs:view',
      icon: HandCoinsIcon,
      nav: false,
      load: () => import('./pages/LoanPage'),
    },
  ],
  entities: [
    { ...runsSurface, group: 'Pay Runs' },
    { ...payslipsSurface, group: 'Pay Runs' },
    { ...paymentsSurface, group: 'Pay Runs' },
    { ...payItemsSurface, group: 'Pay Runs' },
    { ...loansSurface, group: 'Loans & Settlements' },
    { ...settlementsSurface, group: 'Loans & Settlements' },
    { ...salaryComponentsSurface, group: 'Setup' },
    { ...salaryAssignmentsSurface, group: 'Setup' },
    { ...taxBracketsSurface, group: 'Setup' },
    { ...liabilitiesSurface, group: 'Reporting & Tax' },
    { ...remittancesSurface, group: 'Reporting & Tax' },
    { ...leaveDaysSurface, group: 'Reporting & Tax' },
    { ...paidDaysSurface, group: 'Reporting & Tax' },
  ],
});
