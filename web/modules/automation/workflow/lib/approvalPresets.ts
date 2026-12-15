import type { ErpFieldOption, ErpFormPreset } from '@erp/kit/entity';

export const TENANT_TEMPLATE_STATUS_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'published', label: 'Published' },
  { value: 'draft', label: 'Draft' },
  { value: 'archived', label: 'Archived' },
];

export const APPROVAL_CHAIN_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'po-over-10k',
    label: 'POs > 10,000',
    description: 'Two-stage manager and company admin sign-off for high-value purchase orders.',
    values: {
      name: 'Purchase orders over 10,000',
      record_type: 'purchase_order',
      min_amount: 10000,
      is_active: true,
      stages: [
        {
          name: 'Manager review',
          approver: { type: 'role', role: 'manager' },
          required_approvals: 1,
        },
        {
          name: 'Company admin sign-off',
          approver: { type: 'role', role: 'company_admin' },
          required_approvals: 1,
        },
      ],
    },
  },
  {
    id: 'expenses-over-1k',
    label: 'Expenses > 1,000',
    description: 'Supervisor review followed by manager sign-off for expenses from 1,000 and up.',
    values: {
      name: 'Expenses over 1,000',
      record_type: 'expense',
      min_amount: 1000,
      is_active: true,
      stages: [
        {
          name: 'Supervisor review',
          approver: { type: 'role', role: 'supervisor' },
          required_approvals: 1,
        },
        {
          name: 'Manager approval',
          approver: { type: 'role', role: 'manager' },
          required_approvals: 1,
        },
      ],
    },
  },
  {
    id: 'leave-requests',
    label: 'Leave Requests',
    description: 'Single-stage supervisor approval for staff time-off requests.',
    values: {
      name: 'Leave request approval',
      record_type: 'leave_request',
      is_active: true,
      stages: [
        {
          name: 'Supervisor approval',
          approver: { type: 'role', role: 'supervisor' },
          required_approvals: 1,
        },
      ],
    },
  },
  {
    id: 'payroll-runs',
    label: 'Payroll Runs',
    description: 'Dual manager and company admin sign-off before releasing payroll runs.',
    values: {
      name: 'Payroll run sign-off',
      record_type: 'payroll_run',
      is_active: true,
      stages: [
        {
          name: 'Manager review',
          approver: { type: 'role', role: 'manager' },
          required_approvals: 1,
        },
        {
          name: 'Executive sign-off',
          approver: { type: 'role', role: 'company_admin' },
          required_approvals: 1,
        },
      ],
    },
  },
];
