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
import { loansSurface } from './loansSurface';
import { payItemsSurface } from './payItemsSurface';
import { settlementsSurface } from './settlementsSurface';
import {
  salaryAssignmentsSurface,
  salaryComponentsSurface,
  taxBracketsSurface,
} from './setupSurfaces';
import {
  leaveDaysSurface,
  paidDaysSurface,
  paymentsSurface,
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
  description: 'Pay runs, payslips, one-off pay items, salary components, and income-tax bands.',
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
      path: 'import-pay-items',
      title: 'Import pay items',
      permission: 'payroll_runs:create',
      icon: FileUpIcon,
      load: () => import('./pages/ImportPayItemsPage'),
    },
    {
      path: 'correct-hours',
      title: 'Correct paid hours',
      permission: 'payroll_runs:create',
      icon: ClockIcon,
      load: () => import('./pages/CorrectHoursPage'),
    },
    {
      path: 'register',
      title: 'Payroll register',
      permission: 'payroll_runs:view',
      icon: TablePropertiesIcon,
      load: () => import('./pages/PayrollRegisterPage'),
    },
    {
      path: 'final-settlement',
      title: 'Final settlement',
      permission: 'payroll_runs:view',
      icon: DoorOpenIcon,
      load: () => import('./pages/FinalSettlementPage'),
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
    runsSurface,
    payslipsSurface,
    paymentsSurface,
    payItemsSurface,
    loansSurface,
    settlementsSurface,
    salaryComponentsSurface,
    salaryAssignmentsSurface,
    taxBracketsSurface,
    liabilitiesSurface,
    remittancesSurface,
    leaveDaysSurface,
    paidDaysSurface,
  ],
});
