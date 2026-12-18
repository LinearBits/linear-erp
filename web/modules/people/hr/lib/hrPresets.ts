import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const EMPLOYEE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'full-time-salaried',
    label: 'Full-time Salaried',
    description: 'Active full-time staff member on standard monthly payroll.',
    values: {
      employment_status: 'active',
      employment_type: 'full_time',
    },
  },
  {
    id: 'hourly-shift',
    label: 'Hourly / Shift Staff',
    description:
      'Active part-time shift worker; set pay basis to Hourly with an hourly rate if paid by timesheet.',
    values: {
      employment_status: 'active',
      employment_type: 'part_time',
    },
  },
  {
    id: 'new-hire-probation',
    label: 'New Hire on Probation',
    description: 'Full-time joiner starting in probation status.',
    values: {
      employment_status: 'probation',
      employment_type: 'full_time',
    },
  },
  {
    id: 'contractor',
    label: 'Contractor',
    description: 'External or fixed-term contract worker.',
    values: {
      employment_status: 'active',
      employment_type: 'contract',
    },
  },
];

export const DEPARTMENT_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'operations',
    label: 'Operations',
    description: 'Daily store, branch, and business operations.',
    payload: {
      name: 'Operations',
      code: 'OPS',
      is_active: true,
      description: 'Daily store, branch, and business operations.',
    },
  },
  {
    id: 'sales-retail',
    label: 'Sales & Retail',
    description: 'Front-of-house sales, till cashiers, and trade accounts.',
    payload: {
      name: 'Sales & Retail',
      code: 'SALES',
      is_active: true,
      description: 'Front-of-house sales, till cashiers, and trade accounts.',
    },
  },
  {
    id: 'finance-accounting',
    label: 'Finance & Accounting',
    description: 'Bookkeeping, payables, receivables, and financial reporting.',
    payload: {
      name: 'Finance & Accounting',
      code: 'FIN',
      is_active: true,
      description: 'Bookkeeping, payables, receivables, and financial reporting.',
    },
  },
  {
    id: 'people-hr',
    label: 'People & HR',
    description: 'Hiring, onboarding, payroll, and staff wellbeing.',
    payload: {
      name: 'People & HR',
      code: 'HR',
      is_active: true,
      description: 'Hiring, onboarding, payroll, and staff wellbeing.',
    },
  },
  {
    id: 'customer-support',
    label: 'Customer Support',
    description: 'Help desk, returns handling, and post-sale customer care.',
    payload: {
      name: 'Customer Support',
      code: 'SUP',
      is_active: true,
      description: 'Help desk, returns handling, and post-sale customer care.',
    },
  },
  {
    id: 'warehouse-logistics',
    label: 'Warehouse & Logistics',
    description: 'Receiving, stock control, picking, and dispatch.',
    payload: {
      name: 'Warehouse & Logistics',
      code: 'WH',
      is_active: true,
      description: 'Receiving, stock control, picking, and dispatch.',
    },
  },
];

export const LEAVE_TYPE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'annual-21',
    label: 'Annual Leave (21d)',
    description: '21 paid vacation days accrued monthly with up to 5 days carry-over.',
    values: {
      name: 'Annual Leave',
      days_per_year: 21,
      accrual_method: 'monthly',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 5,
      min_notice_days: 7,
    },
  },
  {
    id: 'sick-14',
    label: 'Sick Leave (14d)',
    description: '14 paid medical recovery days granted up front with zero notice.',
    values: {
      name: 'Sick Leave',
      days_per_year: 14,
      accrual_method: 'none',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 0,
    },
  },
  {
    id: 'parental-90',
    label: 'Parental Leave (90d)',
    description: '90 paid family leave days with 30 days advance notice.',
    values: {
      name: 'Parental Leave',
      days_per_year: 90,
      accrual_method: 'none',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 30,
    },
  },
  {
    id: 'unpaid',
    label: 'Unpaid Leave',
    description: 'Unpaid personal time off deducted from payroll when taken.',
    values: {
      name: 'Unpaid Leave',
      days_per_year: 30,
      accrual_method: 'none',
      is_paid: false,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 3,
    },
  },
];

export const LEAVE_TYPE_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'annual-leave',
    label: 'Annual Leave',
    description: '21 paid days/year accrued monthly, up to 5 days carry-over.',
    payload: {
      name: 'Annual Leave',
      days_per_year: 21,
      accrual_method: 'monthly',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 5,
      min_notice_days: 7,
      description: 'Paid annual vacation entitlement accrued monthly.',
    },
  },
  {
    id: 'sick-leave',
    label: 'Sick Leave',
    description: '14 paid days/year granted up front for illness and medical recovery.',
    payload: {
      name: 'Sick Leave',
      days_per_year: 14,
      accrual_method: 'none',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 0,
      description: 'Paid medical and illness recovery leave.',
    },
  },
  {
    id: 'casual-leave',
    label: 'Casual Leave',
    description: '6 paid days/year for short-notice personal errands and emergencies.',
    payload: {
      name: 'Casual Leave',
      days_per_year: 6,
      accrual_method: 'none',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 1,
      description: 'Short-notice personal and emergency days.',
    },
  },
  {
    id: 'parental-leave',
    label: 'Parental Leave',
    description: '90 paid days/year for maternity and paternity leave.',
    payload: {
      name: 'Parental Leave',
      days_per_year: 90,
      accrual_method: 'none',
      is_paid: true,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 30,
      description: 'Paid maternity and paternity family leave.',
    },
  },
  {
    id: 'unpaid-leave',
    label: 'Unpaid Leave',
    description: 'Up to 30 unpaid personal days/year.',
    payload: {
      name: 'Unpaid Leave',
      days_per_year: 30,
      accrual_method: 'none',
      is_paid: false,
      is_active: true,
      carry_over_max_days: 0,
      min_notice_days: 3,
      description: 'Approved unpaid personal time off.',
    },
  },
];
