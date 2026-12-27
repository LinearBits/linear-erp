import {
  defineEntitySurface,
  type ErpActionInput,
  type ErpEntityAction,
  type ErpRecord,
} from '@erp/kit/entity';
import { allGates, isViewersRecord, viewerHasRole } from '@erp/kit/actionRules';
import { callForRecord } from '@erp/components/entityActions';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LOAN_KIND, LOAN_STATUS } from '../lib/loans';

/**
 * Salary advances and staff loans. Asked for by the employee or written by
 * whoever runs payroll, approved by somebody else, paid out once, then taken
 * off pay a month at a time (each instalment is an approved pay item).
 */

const REQUESTED = ['requested'];

function loanFunction(fn: string) {
  const call = callForRecord(fn);
  return async (record: ErpRecord, input: ErpActionInput) => {
    await call(record, input);
    invalidateErpResources('entity:EmployeeLoanEntry:');
    invalidateErpResources('entity:PayrollPayItem:');
  };
}

const NOT_FOR_SELF = {
  when: (record: ErpRecord, ctx: Parameters<typeof viewerHasRole>[0]) =>
    viewerHasRole(ctx, ['owner', 'tenant_admin']) ||
    !isViewersRecord(record, ctx, { employees: ['employee_id'] }),
  whenFields: ['employee_id'],
  unavailableReason: 'Someone else must decide about your own loan',
};

export const LOAN_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'approve',
    label: 'Approve',
    from: ['requested'],
    permission: 'payroll_runs:approve',
    confirm: 'No money moves yet. Pay it out from the loan once it is approved.',
    run: loanFunction('approveEmployeeLoan'),
    done: 'Approved. It can be paid out now.',
    ...allGates(NOT_FOR_SELF, {
      when: (record, ctx) =>
        viewerHasRole(ctx, ['owner', 'tenant_admin']) ||
        !isViewersRecord(record, ctx, { users: ['created_by_id', 'updated_by_id'] }),
      whenFields: ['created_by_id', 'updated_by_id'],
      unavailableReason: 'A loan is approved by someone other than who wrote it',
    }),
  },
  {
    id: 'reject',
    label: 'Turn down',
    from: ['requested'],
    permission: 'payroll_runs:approve',
    danger: true,
    reason: { label: 'Why (the employee reads this)', required: true },
    run: loanFunction('rejectEmployeeLoan'),
    done: 'Turned down',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['approved', 'active'],
    permission: 'payroll_runs:approve',
    danger: true,
    confirm:
      'Use this when the money never left, or came straight back in full. If it was paid out, that payment is taken out of the ledger. Once part of it is repaid, record the rest as a repayment or write it off instead.',
    reason: { label: 'Why it is cancelled', required: true },
    run: loanFunction('cancelEmployeeLoan'),
    done: 'Loan cancelled',
    ...NOT_FOR_SELF,
  },
  {
    id: 'write-off',
    label: 'Write off',
    from: ['active'],
    permission: 'payroll_runs:approve',
    danger: true,
    confirm:
      'The employee no longer owes what is left. It is booked as an expense today, and payroll takes nothing more.',
    reason: { label: 'Why it will not be repaid', required: true },
    run: loanFunction('writeOffEmployeeLoan'),
    done: 'Written off',
    ...NOT_FOR_SELF,
  },
];

export const loansSurface = defineEntitySurface({
  id: 'loans',
  entity: 'EmployeeLoan',
  title: 'Advances and loans',
  noun: 'Advance or loan',
  description:
    'Money lent to staff. Payroll takes it back from their pay each month until nothing is owed.',
  resource: 'payroll_runs',
  recordPage: 'loan',
  titleField: 'principal',
  defaultSort: '-first_deduction_date',
  statusTabs: ['requested', 'approved', 'active', 'settled'],
  initialStatus: '',
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  deletableIn: REQUESTED,
  actions: LOAN_ACTIONS,
  loadPresets: () => import('../lib/payrollPresets').then((m) => m.LOAN_PRESETS),
  fields: [
    {
      key: 'employee_id',
      label: 'Employee',
      type: 'ref',
      editableIn: REQUESTED,
      refEntity: 'Employee',
      required: true,
      column: true,
    },
    {
      key: 'kind',
      label: 'Type',
      type: 'enum',
      editableIn: REQUESTED,
      required: true,
      column: true,
      defaultValue: 'advance',
      options: LOAN_KIND,
    },
    {
      key: 'principal',
      label: 'Amount',
      type: 'money',
      editableIn: REQUESTED,
      required: true,
      column: true,
      placeholder: '1200',
    },
    {
      key: 'outstanding',
      label: 'Still owed',
      type: 'money',
      column: true,
      readOnly: true,
    },
    {
      key: 'installment_amount',
      label: 'Taken each month',
      type: 'money',
      editableIn: REQUESTED,
      column: true,
      hint: 'Leave it blank to take all of it from one pay.',
      placeholder: '200',
    },
    {
      key: 'first_deduction_date',
      label: 'First deduction',
      type: 'date',
      editableIn: REQUESTED,
      required: true,
      column: true,
      defaultFrom: 'today',
      hint: 'The first payroll run that ends on or after this day takes the first part, then one each month.',
    },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: LOAN_STATUS },
    {
      key: 'reason',
      label: 'What it is for',
      type: 'longtext',
      editableIn: REQUESTED,
      column: false,
      placeholder: 'Advance on the pay for March',
    },
    { key: 'decision_note', label: 'Decision note', type: 'text', column: false, readOnly: true },
    { key: 'paid_out_on', label: 'Paid out on', type: 'date', column: false, readOnly: true },
    { key: 'approved_at', label: 'Approved at', type: 'datetime', column: false, readOnly: true },
  ],
});
