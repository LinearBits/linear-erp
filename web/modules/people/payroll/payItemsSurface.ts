import { defineEntitySurface, type ErpEntityAction, type ErpFieldOption } from '@erp/kit/entity';
import { isViewersRecord, viewerHasRole } from '@erp/kit/actionRules';
import { callForRecord } from '@erp/components/entityActions';

/**
 * Pay items: one-off amounts a payroll run adds to or takes from one
 * person's pay (a bonus, a penalty, a correction). Written as drafts,
 * approved by somebody else, then paid by the first run that reaches the date.
 */

export const PAY_ITEM_KIND: readonly ErpFieldOption[] = [
  { value: 'earning', label: 'Adds to pay', tone: 'good' },
  { value: 'deduction', label: 'Comes off pay', tone: 'warn' },
];

const PAY_ITEM_STATUS: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral', selectable: false },
  { value: 'approved', label: 'Waiting for payroll', tone: 'accent', selectable: false },
  { value: 'in_run', label: 'On a payslip', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];

const DRAFT = ['draft'];

const PAY_ITEM_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'approve',
    label: 'Approve',
    from: ['draft'],
    permission: 'payroll_runs:approve',
    confirm: 'The first payroll run whose period reaches its date puts it on the payslip.',
    run: callForRecord('approvePayrollPayItems'),
    done: 'Approved: the next payroll run includes it',
    when: (record, ctx) =>
      viewerHasRole(ctx, ['owner', 'tenant_admin']) ||
      !isViewersRecord(record, ctx, {
        users: ['created_by_id', 'updated_by_id'],
        employees: ['employee_id'],
      }),
    whenFields: ['created_by_id', 'updated_by_id', 'employee_id'],
    unavailableReason: 'A pay item is approved by someone other than who wrote it or who it pays',
  },
  {
    id: 'cancel',
    label: 'Cancel item',
    from: ['draft', 'approved'],
    permission: 'payroll_runs:create',
    danger: true,
    confirm: 'Payroll will not pay it or take it off.',
    reason: { label: 'Why it is cancelled', required: true },
    run: callForRecord('cancelPayrollPayItem'),
    done: 'Pay item cancelled',
    when: (record) =>
      record['source_type'] !== 'employee_loan' && record['source_type'] !== 'final_settlement',
    whenFields: ['source_type'],
    unavailableReason: 'This is part of a loan or a final settlement. Change it there',
  },
];

export const payItemsSurface = defineEntitySurface({
  id: 'pay-items',
  entity: 'PayrollPayItem',
  title: 'Pay items',
  noun: 'Pay item',
  description:
    'One-off amounts for one person: a bonus, penalty, or correction. Approved items go on the next payslip. Sales commission appears here once payroll pays it (HR settings).',
  resource: 'payroll_runs',
  titleField: 'name',
  defaultSort: '-effective_date',
  searchFields: ['name'],
  statusTabs: ['draft', 'approved', 'in_run', 'cancelled'],
  initialStatus: '',
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  deletableIn: DRAFT,
  actions: PAY_ITEM_ACTIONS,
  presets: [
    {
      id: 'bonus',
      label: 'Bonus',
      values: { name: 'Bonus', kind: 'earning', is_taxable: true, books_to: 'expense' },
    },
    {
      id: 'refund',
      label: 'Money they spent for us',
      values: { name: 'Expense refund', kind: 'earning', is_taxable: false, books_to: 'expense' },
    },
    {
      id: 'penalty',
      label: 'Penalty',
      values: { name: 'Penalty', kind: 'deduction', is_taxable: false, books_to: 'expense' },
    },
    {
      id: 'paid-over',
      label: 'Paid over to someone else',
      description: 'A court order or a union fee.',
      values: { name: 'Court order', kind: 'deduction', is_taxable: false, books_to: 'withheld' },
    },
  ],
  fields: [
    {
      key: 'name',
      label: 'What for',
      type: 'text',
      required: true,
      column: true,
      editableIn: DRAFT,
      placeholder: 'e.g. Eid bonus',
      hint: 'The employee reads this on the payslip.',
    },
    {
      key: 'employee_id',
      label: 'Employee',
      type: 'ref',
      refEntity: 'Employee',
      required: true,
      column: true,
      editableIn: DRAFT,
    },
    {
      key: 'kind',
      label: 'Effect on pay',
      type: 'enum',
      required: true,
      column: true,
      editableIn: DRAFT,
      defaultValue: 'earning',
      options: PAY_ITEM_KIND,
    },
    {
      key: 'amount',
      label: 'Amount',
      type: 'money',
      required: true,
      column: true,
      editableIn: DRAFT,
    },
    {
      key: 'effective_date',
      label: 'Due from',
      type: 'date',
      required: true,
      column: true,
      editableIn: DRAFT,
      defaultFrom: 'today',
      hint: 'The first run that ends on or after this day pays it.',
    },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: PAY_ITEM_STATUS },
    {
      key: 'is_taxable',
      label: 'Counts for income tax',
      type: 'boolean',
      column: false,
      editableIn: DRAFT,
      defaultValue: true,
      hint: 'Off for money given back to them, and for a deduction taken after tax.',
    },
    {
      key: 'books_to',
      label: 'Money taken off',
      type: 'enum',
      column: false,
      editableIn: DRAFT,
      defaultValue: 'expense',
      options: [
        { value: 'expense', label: 'Stays with the company' },
        { value: 'withheld', label: 'Is paid over to someone else' },
        { value: 'employee_advance', label: 'Repays an advance or loan', selectable: false },
        { value: 'commission', label: 'Commission owed since it was approved', selectable: false },
      ],
      hint: 'Deductions only. A court order or union fee is paid over; a penalty stays.',
    },
    {
      key: 'source_type',
      label: 'Came from',
      type: 'enum',
      column: false,
      readOnly: true,
      options: [
        { value: 'manual', label: 'Entered by hand' },
        { value: 'import', label: 'Imported file' },
        { value: 'timesheet', label: 'Corrected hours' },
        { value: 'employee_loan', label: 'Advance or loan' },
        { value: 'final_settlement', label: 'Final settlement' },
        { value: 'commission', label: 'Approved commission' },
      ],
    },
    {
      key: 'reason',
      label: 'Notes',
      type: 'longtext',
      column: false,
      editableIn: DRAFT,
    },
    {
      key: 'paid_in_run_id',
      label: 'Payroll run',
      type: 'ref',
      refEntity: 'PayrollRun',
      column: true,
      readOnly: true,
    },
    {
      key: 'payslip_id',
      label: 'Payslip',
      type: 'ref',
      refEntity: 'Payslip',
      column: false,
      readOnly: true,
    },
    { key: 'approved_at', label: 'Approved at', type: 'datetime', column: false, readOnly: true },
  ],
});
