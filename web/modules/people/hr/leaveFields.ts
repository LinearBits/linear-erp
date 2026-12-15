import type { ErpEntityField, ErpFieldOption } from '@erp/kit/entity';

export const EMPLOYEE_REF: ErpEntityField = {
  key: 'employee_id',
  label: 'Employee',
  type: 'ref',
  refEntity: 'Employee',
};

export const LEAVE_TYPE_REF: ErpEntityField = {
  key: 'leave_type_id',
  label: 'Leave type',
  type: 'ref',
  refEntity: 'LeaveType',
};

export const LEAVE_STATUS_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn', selectable: false },
  { value: 'approved', label: 'Approved', tone: 'good', selectable: false },
  { value: 'rejected', label: 'Rejected', tone: 'bad', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];
