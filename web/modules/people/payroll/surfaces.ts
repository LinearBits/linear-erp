import { defineEntitySurface } from '@erp/kit/entity';
import { LIABILITY_OPTIONS as LIABILITIES } from './lib/liabilities';
import { PAYMENT_KIND, PAYMENT_METHOD } from './lib/payments';
import { PAYSLIP_STATUS } from './lib/payslip';
import { PAYSLIP_ACTIONS } from './payslipActions';
import { PAYROLL_RUN_ACTIONS, PAYROLL_RUN_STATUS, PAYROLL_RUN_TYPE } from './runLifecycle';

/**
 * What the payroll functions write: runs, payslips, the liabilities they
 * accrue and the remittances that pay them, and the unpaid leave days they
 * deduct. Their tables are read-only; a run's actions move it. The setup
 * rows people edit are in `setupSurfaces.ts`.
 */

export const runsSurface = defineEntitySurface({
  id: 'runs',
  entity: 'PayrollRun',
  title: 'Payroll runs',
  noun: 'Payroll run',
  recordPage: 'run-detail',
  description: 'Every pay period run, with its totals and where it is in approval and payment.',
  resource: 'payroll_runs',
  titleField: 'run_number',
  defaultSort: '-period_start',
  searchFields: ['run_number'],
  statusTabs: ['calculated', 'approved', 'partially_paid', 'paid', 'error', 'cancelled'],
  initialStatus: '',
  actions: PAYROLL_RUN_ACTIONS,
  fields: [
    { key: 'run_number', label: 'Run', type: 'text', column: true },
    { key: 'run_type', label: 'Type', type: 'enum', column: true, options: PAYROLL_RUN_TYPE },
    { key: 'period_start', label: 'From', type: 'date', column: true },
    { key: 'period_end', label: 'To', type: 'date', column: true },
    { key: 'pay_date', label: 'Pay date', type: 'date', column: true },
    { key: 'employee_count', label: 'Employees', type: 'integer', column: true },
    { key: 'total_net', label: 'Net pay', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: PAYROLL_RUN_STATUS },
    { key: 'total_gross', label: 'Gross pay', type: 'money', column: false },
    { key: 'total_tax', label: 'Income tax', type: 'money', column: false },
    { key: 'total_deductions', label: 'Deductions', type: 'money', column: false },
    {
      key: 'total_employer_contributions',
      label: 'Employer contributions',
      type: 'money',
      column: false,
    },
    {
      key: 'total_employer_benefits',
      label: 'Employer benefits',
      type: 'money',
      column: false,
    },
    { key: 'accrual_date', label: 'Cost booked on', type: 'date', column: false },
    { key: 'payment_date', label: 'Last paid on', type: 'date', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
    { key: 'approved_at', label: 'Approved at', type: 'datetime', column: false },
    { key: 'created_at', label: 'Calculated at', type: 'datetime', column: false },
  ],
});

export const payslipsSurface = defineEntitySurface({
  id: 'payslips',
  entity: 'Payslip',
  title: 'Payslips',
  noun: 'Payslip',
  recordPage: 'payslip',
  description: 'Each employee’s pay for a period: gross, deductions, tax, and net.',
  resource: 'payslips',
  titleField: 'employee_name',
  defaultSort: '-period_end',
  searchFields: ['employee_name'],
  statusTabs: ['draft', 'finalized', 'paid', 'cancelled'],
  actions: PAYSLIP_ACTIONS,
  fields: [
    { key: 'employee_name', label: 'Employee', type: 'text', column: true },
    { key: 'period_end', label: 'Period end', type: 'date', column: true },
    { key: 'gross_pay', label: 'Gross', type: 'money', column: true },
    { key: 'total_deductions', label: 'Deductions', type: 'money', column: true },
    { key: 'net_pay', label: 'Net', type: 'money', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: PAYSLIP_STATUS,
    },
    { key: 'payroll_run_id', label: 'Run', type: 'ref', refEntity: 'PayrollRun', column: true },
    // Not a column (the name is): it lets `?f.employee_id=` open one person's payslips.
    {
      key: 'employee_id',
      label: 'Employee record',
      type: 'ref',
      refEntity: 'Employee',
      column: false,
    },
    { key: 'period_start', label: 'Period start', type: 'date', column: false },
    { key: 'base_salary', label: 'Base salary', type: 'money', column: false },
    { key: 'total_earnings', label: 'Earnings on top of base', type: 'money', column: false },
    { key: 'unpaid_leave_days', label: 'Unpaid days', type: 'number', column: false },
    {
      key: 'unpaid_leave_deduction',
      label: 'Unpaid days and lateness',
      type: 'money',
      column: false,
    },
    {
      key: 'benefit_deduction_pre_tax',
      label: 'Benefits (pre-tax)',
      type: 'money',
      column: false,
    },
    {
      key: 'benefit_deduction_post_tax',
      label: 'Benefits (post-tax)',
      type: 'money',
      column: false,
    },
    { key: 'taxable_pay', label: 'Taxable pay', type: 'money', column: false },
    { key: 'tax_amount', label: 'Income tax', type: 'money', column: false },
    {
      key: 'employer_contributions',
      label: 'Employer contributions',
      type: 'money',
      column: false,
    },
    {
      key: 'employer_benefit_contribution',
      label: 'Employer benefit contribution',
      type: 'money',
      column: false,
    },
    { key: 'paid_on', label: 'Paid on', type: 'date', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const liabilitiesSurface = defineEntitySurface({
  id: 'liabilities',
  entity: 'PayrollLiability',
  title: 'Payroll liabilities',
  noun: 'Payroll liability',
  description: 'Withholdings and contributions payroll owes to the tax office and providers.',
  resource: 'payroll_runs',
  titleField: 'liability',
  defaultSort: '-created_at',
  fields: [
    { key: 'liability', label: 'Liability', type: 'enum', column: true, options: LIABILITIES },
    { key: 'outstanding', label: 'Outstanding', type: 'money', column: true },
    { key: 'updated_at', label: 'Updated', type: 'datetime', column: true },
  ],
});

export const remittancesSurface = defineEntitySurface({
  id: 'remittances',
  entity: 'PayrollRemittance',
  title: 'Remittances',
  noun: 'Remittance',
  description: 'Payments of payroll liabilities, each posted to the ledger.',
  resource: 'payroll_runs',
  titleField: 'reference',
  defaultSort: '-payment_date',
  searchFields: ['reference'],
  fields: [
    { key: 'reference', label: 'Reference', type: 'text', column: true },
    { key: 'liability', label: 'Liability', type: 'enum', column: true, options: LIABILITIES },
    { key: 'amount', label: 'Amount', type: 'money', column: true },
    { key: 'payment_date', label: 'Paid on', type: 'date', column: true },
    {
      key: 'payment_account_id',
      label: 'Paid from',
      type: 'ref',
      refEntity: 'Account',
      column: true,
    },
  ],
});

export const paymentsSurface = defineEntitySurface({
  id: 'payments',
  entity: 'PayrollPayment',
  title: 'Salary payments',
  noun: 'Salary payment',
  description: 'What payroll runs paid out, from which account, and the payments that came back.',
  resource: 'payroll_runs',
  titleField: 'payment_date',
  defaultSort: '-payment_date',
  searchFields: ['reference'],
  statusField: 'kind',
  allowCreate: false,
  allowEdit: false,
  allowDelete: false,
  fields: [
    { key: 'payment_date', label: 'Date', type: 'date', column: true },
    { key: 'payroll_run_id', label: 'Run', type: 'ref', refEntity: 'PayrollRun', column: true },
    { key: 'kind', label: 'Payment', type: 'enum', column: true, options: PAYMENT_KIND },
    { key: 'method', label: 'How', type: 'enum', column: true, options: PAYMENT_METHOD },
    { key: 'payslip_count', label: 'Employees', type: 'integer', column: true },
    { key: 'amount', label: 'Amount', type: 'money', column: true },
    { key: 'reference', label: 'Reference', type: 'text', column: true },
    {
      key: 'payment_account_id',
      label: 'Paid from',
      type: 'ref',
      refEntity: 'Account',
      column: false,
    },
    { key: 'payslip_id', label: 'Payslip', type: 'ref', refEntity: 'Payslip', column: false },
    { key: 'reason', label: 'What went wrong', type: 'text', column: false },
    { key: 'created_at', label: 'Recorded at', type: 'datetime', column: false },
  ],
});

export const paidDaysSurface = defineEntitySurface({
  id: 'paid-days',
  entity: 'PayrollPaidDay',
  title: 'Paid days off',
  noun: 'Paid day off',
  description: 'Leave and public holidays that payroll runs paid hourly staff, day by day.',
  resource: 'payroll_runs',
  titleField: 'paid_day',
  defaultSort: '-paid_day',
  statusTabs: ['paid', 'recovered'],
  allowCreate: false,
  allowEdit: false,
  allowDelete: false,
  fields: [
    { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee', column: true },
    { key: 'paid_day', label: 'Date', type: 'date', column: true },
    {
      key: 'kind',
      label: 'Paid for',
      type: 'enum',
      column: true,
      options: [
        { value: 'paid_leave', label: 'Paid leave', tone: 'neutral' },
        { value: 'holiday', label: 'Public holiday', tone: 'neutral' },
      ],
    },
    { key: 'hours', label: 'Hours', type: 'number', column: true },
    { key: 'amount', label: 'Pay', type: 'money', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'paid', label: 'Paid', tone: 'good' },
        { value: 'recovered', label: 'Taken back', tone: 'warn' },
      ],
    },
    { key: 'payroll_run_id', label: 'Run', type: 'ref', refEntity: 'PayrollRun', column: true },
    { key: 'payslip_id', label: 'Payslip', type: 'ref', refEntity: 'Payslip', column: false },
    {
      key: 'recovered_in_run_id',
      label: 'Taken back in run',
      type: 'ref',
      refEntity: 'PayrollRun',
      column: false,
    },
    {
      key: 'leave_request_id',
      label: 'Leave request',
      type: 'ref',
      refEntity: 'LeaveRequest',
      column: false,
    },
  ],
});

export const leaveDaysSurface = defineEntitySurface({
  id: 'leave-days',
  entity: 'PayrollLeaveDay',
  title: 'Days taken off pay',
  noun: 'Day taken off pay',
  description:
    'Unpaid leave, absences and late days payroll took off salaries, and the ones it gave back.',
  resource: 'payroll_runs',
  titleField: 'leave_day',
  defaultSort: '-leave_day',
  allowCreate: false,
  allowEdit: false,
  allowDelete: false,
  fields: [
    { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee', column: true },
    { key: 'leave_day', label: 'Date', type: 'date', column: true },
    {
      key: 'reason',
      label: 'Reason',
      type: 'enum',
      column: true,
      options: [
        { value: 'leave', label: 'Unpaid leave' },
        { value: 'absence', label: 'Absent' },
        { value: 'late', label: 'Late' },
      ],
    },
    { key: 'minutes', label: 'Minutes late', type: 'number', column: true },
    { key: 'amount', label: 'Deduction', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'text', column: true },
    { key: 'payroll_run_id', label: 'Run', type: 'ref', refEntity: 'PayrollRun', column: true },
    { key: 'payslip_id', label: 'Payslip', type: 'ref', refEntity: 'Payslip', column: false },
    {
      key: 'leave_request_id',
      label: 'Leave request',
      type: 'ref',
      refEntity: 'LeaveRequest',
      column: false,
    },
  ],
});
