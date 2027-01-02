import type { ErpActionInput, ErpEntityAction, ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { callForRecord } from '@erp/components/entityActions';
import {
  allGates,
  isViewersRecord,
  notAwaitingApproval,
  viewerHasRole,
} from '@erp/kit/actionRules';

/** processing → calculated → approved → (partially paid) → paid; error and cancelled are final. Only the server moves it. */
export const PAYROLL_RUN_STATUS: readonly ErpFieldOption[] = [
  { value: 'processing', label: 'Calculating', tone: 'warn', selectable: false },
  { value: 'calculated', label: 'Calculated', tone: 'accent', selectable: false },
  { value: 'approved', label: 'Approved', tone: 'good', selectable: false },
  { value: 'partially_paid', label: 'Partly paid', tone: 'warn', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
  { value: 'error', label: 'Failed', tone: 'bad', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];

/** What a run pays: the month for everyone, pay items outside it, or somebody's last pay. */
export const PAYROLL_RUN_TYPE: readonly ErpFieldOption[] = [
  { value: 'regular', label: 'Regular' },
  { value: 'off_cycle', label: 'Off-cycle', tone: 'accent' },
  { value: 'final', label: 'Final pay', tone: 'warn' },
];

/** A run status as its chip option; an unknown status shows as itself. */
export function payrollRunStatusOption(value: unknown): ErpFieldOption {
  const status = typeof value === 'string' ? value : '';
  return (
    PAYROLL_RUN_STATUS.find((o) => o.value === status) ?? { value: status, label: status || '—' }
  );
}

/** A run action by `payroll_run_id`; the company comes from the open workspace. Its payslips re-read after. */
function runFunction(fn: string) {
  const call = callForRecord(fn, { idKey: 'payroll_run_id' });
  return async (record: ErpRecord, input: ErpActionInput) => {
    await call(record, input);
    invalidateErpResources('entity:Payslip:');
    invalidateErpResources('entity:PayrollLiability:');
    invalidateErpResources('entity:PayrollPayItem:');
    invalidateErpResources('entity:PayrollPayment:');
    invalidateErpResources('entity:ApprovalWorkflow:');
  };
}

/**
 * Calculating and cancelling are `payrollrun:create`, paying is `payrollrun:edit`, approving and
 * reversing are `payrollrun:approve`. A run on an approval chain is decided in Approvals.
 */
export const PAYROLL_RUN_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'submit',
    label: 'Request approval',
    from: ['calculated'],
    permission: 'payroll_runs:create',
    run: runFunction('submitPayrollRun'),
    done: 'Approval requested. A run no approver covers is approved at once.',
  },
  {
    id: 'approve',
    label: 'Approve',
    from: ['calculated'],
    permission: 'payroll_runs:approve',
    confirm:
      'Posts the payroll journal and finalizes every payslip. A run waiting on an approval chain is decided in Approvals instead.',
    run: runFunction('approvePayrollRun'),
    done: 'Run approved: its payslips are final',
    ...allGates(
      // Who ran it approves it only as the owner or tenant admin nobody else can stand in for.
      {
        when: (record, ctx) =>
          viewerHasRole(ctx, ['owner', 'tenant_admin']) ||
          !isViewersRecord(record, ctx, { users: ['created_by_id'] }),
        whenFields: ['created_by_id'],
        unavailableReason: 'A payroll run is approved by someone other than who ran it',
      },
      notAwaitingApproval(),
    ),
  },
  {
    id: 'booking-date',
    label: 'Change booking date',
    from: ['calculated'],
    permission: 'payroll_runs:approve',
    confirm:
      'The cost of this run is booked in the ledger on the last day of its period. Change it only when that month is closed: pick a day in the first open month.',
    input: { key: 'accrual_date', label: 'Book the cost on', type: 'date', required: true },
    run: (record, input) =>
      callErpFunction('changePayrollBookingDate', {
        payroll_run_id: record.id,
        accrual_date: typeof input.value === 'string' ? input.value.slice(0, 10) : '',
      }),
    done: 'Booking date changed',
  },
  {
    id: 'pay',
    label: 'Pay employees',
    from: ['approved', 'partially_paid'],
    permission: 'payroll_runs:edit',
    confirm:
      'Everyone not paid yet is paid today from the company’s payroll bank account. To pay some people in cash, from another account, or on another day, open the run instead.',
    run: runFunction('payPayrollRun'),
    done: 'Employees paid',
  },
  {
    id: 'reverse',
    label: 'Reverse approval',
    from: ['approved'],
    permission: 'payroll_runs:approve',
    danger: true,
    confirm:
      'Posts the mirror journal, takes its withholdings back off the liabilities, and cancels its payslips so the period can be run again. A run that paid somebody is corrected with a pay item in the next run instead.',
    reason: { label: 'Why it is reversed', required: true },
    run: runFunction('reversePayrollRun'),
    done: 'Approval reversed. The period is free for a corrected run.',
  },
  {
    id: 'cancel',
    label: 'Cancel run',
    from: ['processing', 'calculated', 'error'],
    permission: 'payroll_runs:create',
    danger: true,
    confirm: 'Its draft payslips are discarded and the period can be run again.',
    run: runFunction('cancelPayrollRun'),
    done: 'Run cancelled. Its period is free for a new run.',
  },
];
