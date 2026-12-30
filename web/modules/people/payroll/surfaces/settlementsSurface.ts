import { defineEntitySurface, type ErpEntityAction } from '@erp/kit/entity';
import { allGates, notViewersOwn, viewerHasRole } from '@erp/kit/actionRules';
import { callForRecord } from '@erp/components/entityActions';
import { LEAVING_AS, SETTLEMENT_STATUS } from '../lib/finalSettlement';

/**
 * Final settlements: what leavers are owed besides their last salary. Written
 * by one person, approved by another, and paid by the final pay run.
 */

const NOT_OWN = notViewersOwn(
  { employees: ['employee_id'] },
  'Someone else must decide about your own settlement',
);

export const SETTLEMENT_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'approve',
    label: 'Approve',
    from: ['draft'],
    permission: 'payroll_runs:approve',
    confirm:
      'Its lines go on the employee’s final payslip, and the leave it pays comes off their balance.',
    run: callForRecord('approveFinalSettlement'),
    done: 'Approved. Calculate the final pay to put it on a payslip.',
    ...allGates(NOT_OWN, {
      when: (record, ctx) =>
        viewerHasRole(ctx, ['owner', 'tenant_admin']) || record['prepared_by'] !== ctx.userId,
      whenFields: ['prepared_by'],
      unavailableReason: 'A settlement is approved by someone other than who prepared it',
    }),
  },
  {
    id: 'discard',
    label: 'Discard',
    from: ['draft'],
    permission: 'payroll_runs:create',
    danger: true,
    reason: { label: 'Why it is discarded', required: true },
    run: callForRecord('cancelFinalSettlement'),
    done: 'Settlement discarded',
    ...NOT_OWN,
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['approved'],
    permission: 'payroll_runs:approve',
    danger: true,
    confirm:
      'Its lines are withdrawn and the leave days go back to the balance. Once a payroll run has it, cancel or reverse that run first.',
    reason: { label: 'Why it is cancelled', required: true },
    run: callForRecord('cancelFinalSettlement'),
    done: 'Settlement cancelled',
    ...NOT_OWN,
  },
];

export const settlementsSurface = defineEntitySurface({
  id: 'settlements',
  entity: 'FinalSettlement',
  title: 'Final settlements',
  noun: 'Final settlement',
  description:
    'What people who left were owed besides their last salary: unused leave, end of service, other pay, and what was taken off.',
  resource: 'payroll_runs',
  recordPage: 'final-settlement',
  titleField: 'employee_id',
  defaultSort: '-last_day',
  statusTabs: ['draft', 'approved', 'cancelled'],
  initialStatus: '',
  actions: SETTLEMENT_ACTIONS,
  fields: [
    { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee', column: true },
    { key: 'last_day', label: 'Last day', type: 'date', column: true },
    { key: 'leaving_as', label: 'Left', type: 'enum', column: true, options: LEAVING_AS },
    { key: 'total_pay', label: 'Pay', type: 'money', column: true },
    { key: 'total_deductions', label: 'Taken off', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: SETTLEMENT_STATUS },
    { key: 'prepared_at', label: 'Prepared', type: 'datetime', column: false },
    { key: 'approved_at', label: 'Approved', type: 'datetime', column: false },
    { key: 'cancel_reason', label: 'Why it was cancelled', type: 'text', column: false },
  ],
});
