import { MODULE_SETTINGS_BACKEND_MODULES } from '@erp/kit/settingsPermissions';
import { opts } from './selectOptions';
import type { ModuleSettingsSchema } from './settingsSchemaTypes';

/* The back office's typed module settings (see `settingsSchema.ts`): HR, payroll, reports and workflows. */

export const HR_SETTINGS: ModuleSettingsSchema = {
  category: 'hr',
  title: 'HR',
  description: 'Employee numbers, leave decisions and the working day.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.hr,
  sections: [
    {
      title: 'Employee numbers',
      fields: [
        {
          key: 'employee_number_auto',
          label: 'Number new employees automatically',
          type: 'boolean',
          defaultValue: false,
          hint: 'A number typed by hand is kept.',
        },
        {
          key: 'employee_number_prefix',
          label: 'Prefix',
          type: 'text',
          defaultValue: 'EMP-',
          maxLength: 10,
          pattern: /^[A-Za-z0-9/_-]*$/,
          patternHint: 'letters, digits, -, _ or /',
        },
        {
          key: 'employee_number_digits',
          label: 'Digits',
          type: 'integer',
          defaultValue: 4,
          min: 1,
          max: 10,
        },
      ],
    },
    {
      title: 'Leave and attendance',
      fields: [
        {
          key: 'leave_manager_hours',
          label: 'A manager decides leave within',
          type: 'integer',
          defaultValue: 48,
          min: 1,
          max: 720,
          unit: 'hours',
          hint: 'After that, company admins may decide it too.',
        },
        {
          key: 'workday_start',
          label: 'The working day starts at',
          type: 'time',
          defaultValue: '',
          hint: 'Empty turns late clock-ins off.',
        },
        {
          key: 'late_grace_minutes',
          label: 'Late after',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 240,
          unit: 'minutes of grace',
        },
      ],
    },
  ],
};

export const PAYROLL_SETTINGS: ModuleSettingsSchema = {
  category: 'payroll',
  title: 'Payroll',
  description: 'Pay day, days off, overtime and pay periods.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.payroll,
  sections: [
    {
      title: 'Pay',
      fields: [
        {
          key: 'pay_day',
          label: 'Pay day',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 31,
          hint: '0 pays on the last day of the period; 1–31 that day of the month.',
          zeroLabel: 'Last day of the period',
        },
        {
          key: 'unpaid_leave_day_basis',
          label: 'A day of unpaid leave costs',
          type: 'select',
          defaultValue: 'working_days',
          options: opts([
            ['working_days', 'Salary ÷ working days in the period'],
            ['calendar_30', 'Monthly salary ÷ 30'],
          ]),
        },
        {
          key: 'standard_daily_hours',
          label: 'Hours in a working day',
          type: 'number',
          defaultValue: 8,
          min: 1,
          max: 24,
          unit: 'hours',
          hint: 'What a day of approved paid leave pays hourly staff, less the hours their timesheet has for that day.',
        },
        {
          key: 'hourly_holiday_pay',
          label: 'Public holidays for hourly staff',
          type: 'select',
          defaultValue: 'off',
          options: opts([
            ['off', 'Not paid'],
            ['when_not_worked', 'Paid, less the hours worked that day'],
            ['always', 'Paid in full, on top of hours worked'],
          ]),
        },
        {
          key: 'staff_loan_requests',
          label: 'Staff can ask for salary advances and loans',
          type: 'boolean',
          defaultValue: false,
          hint: 'From their Me page. Someone who approves payroll still decides.',
        },
        {
          key: 'enforce_pay_period',
          label: 'Payroll runs must match a pay period',
          type: 'boolean',
          defaultValue: false,
        },
      ],
    },
    {
      title: 'Sales commission',
      fields: [
        {
          key: 'commission_with_payroll',
          label: 'Pay commission with payroll',
          type: 'boolean',
          defaultValue: false,
          hint: 'On: each payroll run adds the commission approved for what was earned by the end of its period. Off: it is marked paid on the Commissions page.',
        },
        {
          key: 'commission_pay_name',
          label: 'Name of commission on the payslip',
          type: 'text',
          defaultValue: 'Sales commission',
          maxLength: 120,
          pattern: /\S/,
          patternHint: 'a name',
        },
        {
          key: 'commission_taxable',
          label: 'Commission counts for income tax',
          type: 'boolean',
          defaultValue: true,
        },
      ],
    },
    {
      title: 'Overtime',
      fields: [
        {
          key: 'overtime_enabled',
          label: 'Pay overtime to hourly staff',
          type: 'boolean',
          defaultValue: false,
        },
        {
          key: 'overtime_after_hours',
          label: 'Overtime starts after',
          type: 'number',
          defaultValue: 8,
          min: 1,
          max: 24,
          unit: 'hours a day',
        },
        {
          key: 'overtime_multiplier',
          label: 'Overtime rate',
          type: 'number',
          defaultValue: 1.5,
          min: 1,
          max: 5,
          unit: '× the hourly rate',
        },
      ],
    },
  ],
};

export const REPORTS_SETTINGS: ModuleSettingsSchema = {
  category: 'reports',
  title: 'Reports',
  description: 'The period reports open on, auto-refresh and the export file type.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.reports,
  sections: [
    {
      title: 'Reports',
      fields: [
        {
          key: 'default_date_range',
          label: 'Reports open on',
          type: 'select',
          defaultValue: 'report_default',
          options: opts([
            ['report_default', 'Each report’s own period'],
            ['today', 'Today'],
            ['this_week', 'This week'],
            ['this_month', 'This month'],
            ['this_quarter', 'This quarter'],
            ['this_year', 'This year'],
            ['last_month', 'Last month'],
            ['last_quarter', 'Last quarter'],
            ['last_year', 'Last year'],
          ]),
        },
        {
          key: 'default_export_format',
          label: 'Export files as',
          type: 'select',
          defaultValue: 'csv',
          options: opts([
            ['csv', 'CSV'],
            ['xlsx', 'Excel (XLSX)'],
          ]),
        },
        {
          key: 'auto_refresh',
          label: 'Refresh reports automatically',
          type: 'boolean',
          defaultValue: false,
        },
        {
          key: 'refresh_interval_minutes',
          label: 'Refresh every',
          type: 'integer',
          defaultValue: 5,
          min: 1,
          max: 60,
          unit: 'minutes',
        },
      ],
    },
  ],
};

export const WORKFLOW_SETTINGS: ModuleSettingsSchema = {
  category: 'workflow',
  title: 'Workflow',
  description: 'Approvals, run history and failure alerts.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.workflow,
  sections: [
    {
      title: 'Approvals',
      fields: [
        {
          key: 'default_approvers',
          label: 'Requests with no approval chain go to',
          type: 'select',
          defaultValue: 'supervisor_then_admin',
          options: opts([
            ['supervisor_then_admin', 'A supervisor, then the company admin'],
            ['admin_only', 'The company admin'],
          ]),
        },
        {
          key: 'allow_admin_self_approval',
          label: 'An admin may approve their own request when nobody else can',
          type: 'boolean',
          defaultValue: true,
        },
        {
          key: 'approval_reminder_hours',
          label: 'Remind approvers',
          type: 'select',
          defaultValue: 0,
          options: opts([
            [0, 'Never'],
            [4, 'Every 4 hours'],
            [8, 'Every 8 hours'],
            [24, 'Every day'],
            [48, 'Every 2 days'],
            [72, 'Every 3 days'],
          ]),
        },
        {
          key: 'approval_expiry_days',
          label: 'Reject a waiting request after',
          type: 'select',
          defaultValue: 0,
          options: opts([
            [0, 'Never'],
            [3, '3 days'],
            [7, '7 days'],
            [14, '14 days'],
            [30, '30 days'],
            [60, '60 days'],
            [90, '90 days'],
          ]),
        },
      ],
    },
    {
      title: 'Runs',
      fields: [
        {
          key: 'run_history_retention_days',
          label: 'Keep run history for',
          type: 'select',
          defaultValue: 0,
          options: opts([
            [0, 'Forever'],
            [30, '30 days'],
            [90, '90 days'],
            [180, '180 days'],
            [365, 'A year'],
          ]),
        },
        {
          key: 'failed_run_notify',
          label: 'Tell about a failed run',
          type: 'select',
          defaultValue: 'off',
          options: opts([
            ['off', 'Nobody'],
            ['admins', 'Admins'],
            ['managers', 'Managers'],
          ]),
        },
      ],
    },
  ],
};
