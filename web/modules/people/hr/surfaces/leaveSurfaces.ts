import { callForRecord } from '@erp/components/entityActions';
import { allGates, notAwaitingApproval, notViewersOwn } from '@erp/kit/actionRules';
import { isoDayOf, localIsoDay } from '@erp/kit/days';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { EMPLOYEE_REF, LEAVE_STATUS_OPTIONS, LEAVE_TYPE_REF } from '../lib/leaveFields';

/** Approving and cancelling leave move the employee's balance. */
function movingBalances(fn: string) {
  const call = callForRecord(fn);
  return async (record: ErpRecord, input: ErpActionInput) => {
    await call(record, input);
    invalidateErpResources('entity:LeaveBalance:');
  };
}

export const leaveRequestsSurface = defineEntitySurface({
  id: 'leave-requests',
  entity: 'LeaveRequest',
  title: 'Leave requests',
  noun: 'Leave request',
  description:
    'Time-off requests and their decisions. Requests on an approval chain are decided in Approvals.',
  resource: 'employees',
  titleField: 'employee_id',
  defaultSort: '-start_date',
  statusTabs: ['pending', 'approved', 'rejected', 'cancelled'],
  actions: [
    {
      id: 'approve',
      label: 'Approve',
      from: ['pending'],
      permission: 'leave_requests:approve',
      run: movingBalances('approveLeaveRequest'),
      done: 'Leave approved',
      ...allGates(
        notViewersOwn({ employees: ['employee_id'] }, "You can't approve your own leave request"),
        notAwaitingApproval(),
      ),
    },
    {
      id: 'reject',
      label: 'Reject',
      from: ['pending'],
      permission: 'leave_requests:approve',
      danger: true,
      reason: { label: 'Reason (the employee sees this)', required: true },
      run: callForRecord('rejectLeaveRequest'),
      done: 'Leave request rejected',
      ...allGates(
        notViewersOwn({ employees: ['employee_id'] }, "You can't reject your own leave request"),
        notAwaitingApproval(),
      ),
    },
    {
      id: 'cancel',
      label: 'Cancel leave',
      from: ['pending', 'approved'],
      permission: 'employees:view',
      danger: true,
      confirm:
        'Approved days go back to the leave balance. Leave that has started cannot be cancelled.',
      run: movingBalances('cancelLeaveRequest'),
      done: 'Leave request cancelled',
      when: (record, ctx) => {
        const start = isoDayOf(record['start_date']);
        return record['status'] !== 'approved' || !start || start > localIsoDay(ctx.now);
      },
      whenFields: ['status', 'start_date'],
      unavailableReason: 'Approved leave that has started cannot be cancelled',
    },
  ],
  fields: [
    { ...EMPLOYEE_REF, column: true },
    { ...LEAVE_TYPE_REF, column: true },
    { key: 'start_date', label: 'Starts', type: 'date', column: true },
    { key: 'end_date', label: 'Ends', type: 'date', column: true },
    { key: 'days', label: 'Working days', type: 'number', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: LEAVE_STATUS_OPTIONS,
    },
    { key: 'reason', label: 'Reason', type: 'longtext', column: false },
    { key: 'rejection_reason', label: 'Rejected because', type: 'longtext', column: false },
    { key: 'approved_at', label: 'Decided at', type: 'datetime', column: false },
    { key: 'created_at', label: 'Requested at', type: 'datetime', column: false },
  ],
});

export const leaveBalancesSurface = defineEntitySurface({
  id: 'leave-balances',
  entity: 'LeaveBalance',
  title: 'Leave balances',
  noun: 'Leave balance',
  description:
    'Days each employee has left per leave type and year. Approvals and cancellations move them.',
  resource: 'employees',
  titleField: 'employee_id',
  defaultSort: '-year',
  fields: [
    { ...EMPLOYEE_REF, column: true },
    { ...LEAVE_TYPE_REF, column: true },
    { key: 'year', label: 'Year', type: 'text', column: true },
    { key: 'balance', label: 'Days left', type: 'number', column: true },
    { key: 'used_days', label: 'Days used', type: 'number', column: true },
    { key: 'updated_at', label: 'Updated', type: 'datetime', column: false },
  ],
  actions: [
    {
      id: 'add-day',
      label: 'Credit +1 day',
      permission: 'employees:edit',
      reason: { label: 'Reason for leave balance adjustment', required: true },
      run: async (record, input) => {
        await callErpFunction('adjustLeaveBalance', {
          employee_id: String(record['employee_id'] ?? ''),
          leave_type_id: String(record['leave_type_id'] ?? ''),
          year: Number(record['year'] ?? new Date().getFullYear()),
          days: 1,
          reason: input.reason || 'Manual credit',
        });
        invalidateErpResources('entity:LeaveBalance:');
        invalidateErpResources('entity:LeaveBalanceAdjustment:');
      },
      done: 'Added +1 leave day',
    },
    {
      id: 'deduct-day',
      label: 'Deduct 1 day',
      permission: 'employees:edit',
      danger: true,
      reason: { label: 'Reason for leave balance deduction', required: true },
      run: async (record, input) => {
        await callErpFunction('adjustLeaveBalance', {
          employee_id: String(record['employee_id'] ?? ''),
          leave_type_id: String(record['leave_type_id'] ?? ''),
          year: Number(record['year'] ?? new Date().getFullYear()),
          days: -1,
          reason: input.reason || 'Manual deduction',
        });
        invalidateErpResources('entity:LeaveBalance:');
        invalidateErpResources('entity:LeaveBalanceAdjustment:');
      },
      done: 'Deducted 1 leave day',
    },
  ],
});

export const leaveAdjustmentsSurface = defineEntitySurface({
  id: 'leave-adjustments',
  entity: 'LeaveBalanceAdjustment',
  title: 'Balance adjustments',
  noun: 'Balance adjustment',
  description:
    'Audit trail of every manual credit or deduction applied to employee leave balances.',
  resource: 'employees',
  titleField: 'reason',
  defaultSort: '-created_at',
  searchFields: ['reason'],
  allowCreate: false,
  allowEdit: false,
  allowDelete: false,
  fields: [
    { ...EMPLOYEE_REF, column: true },
    { ...LEAVE_TYPE_REF, column: true },
    { key: 'year', label: 'Year', type: 'text', column: true },
    { key: 'days', label: 'Delta (days)', type: 'number', column: true },
    { key: 'balance_after', label: 'Balance after', type: 'number', column: true },
    { key: 'reason', label: 'Reason', type: 'text', column: true },
    { key: 'created_at', label: 'When', type: 'datetime', column: true },
  ],
});

export const leaveTypesSurface = defineEntitySurface({
  id: 'leave-types',
  entity: 'LeaveType',
  title: 'Leave types',
  noun: 'Leave type',
  description:
    'Leave categories and their yearly entitlement. An inactive type stays on past requests.',
  resource: 'employees',
  titleField: 'name',
  defaultSort: 'name',
  searchFields: ['name'],
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  loadPresets: () => import('../lib/leavePresets').then((m) => m.LEAVE_TYPE_PRESETS),
  loadStarterTemplates: () => import('../lib/leavePresets').then((m) => m.LEAVE_TYPE_STARTERS),
  fields: [
    {
      key: 'name',
      label: 'Leave type',
      type: 'text',
      required: true,
      column: true,
      placeholder: 'Annual leave',
    },
    { key: 'days_per_year', label: 'Days / year', type: 'number', column: true, placeholder: '21' },
    {
      key: 'accrual_method',
      label: 'Accrual',
      type: 'enum',
      column: true,
      defaultValue: 'none',
      options: [
        { value: 'none', label: 'Up front' },
        { value: 'monthly', label: 'Monthly', tone: 'accent' },
      ],
      hint: 'Monthly earns a twelfth of the yearly days each month employed.',
    },
    { key: 'is_paid', label: 'Paid', type: 'boolean', column: true, defaultValue: true },
    { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
    {
      key: 'carry_over_max_days',
      label: 'Days carried into next year',
      type: 'number',
      column: false,
      defaultValue: 0,
      hint: '0: unused days lapse at the year end.',
      placeholder: '5',
    },
    {
      key: 'leaving_payout',
      label: 'When somebody leaves',
      type: 'enum',
      column: false,
      defaultValue: 'none',
      options: [
        { value: 'none', label: 'Unused days are not paid' },
        { value: 'earned', label: 'Pay days earned by the last day' },
        { value: 'balance', label: 'Pay the whole balance' },
      ],
      hint: 'The final settlement pays them from this.',
    },
    {
      key: 'min_notice_days',
      label: 'Notice needed (days)',
      type: 'integer',
      column: false,
      defaultValue: 0,
      hint: 'A request must start at least this many days ahead. HR can still book it at once.',
      placeholder: '7',
    },
    {
      key: 'description',
      label: 'Description',
      type: 'longtext',
      column: false,
      placeholder: 'Who can take it, and what they need to show.',
    },
  ],
});
