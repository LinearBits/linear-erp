import { humanize, type ErpFieldOption } from '@erp/kit/entity';

/**
 * Status labels and tones for the records an employee profile and the
 * self-service page show (their own modules' surfaces use the same words).
 */

const opt = (value: string, label: string, tone: ErpFieldOption['tone']): ErpFieldOption => ({
  value,
  label,
  tone,
});

export const LEAVE_STATUS = [
  opt('pending', 'Pending', 'warn'),
  opt('approved', 'Approved', 'good'),
  opt('rejected', 'Rejected', 'bad'),
  opt('cancelled', 'Cancelled', 'neutral'),
];

export const EMPLOYMENT_STATUS = [
  opt('active', 'Active', 'good'),
  opt('probation', 'Probation', 'accent'),
  opt('on_leave', 'On leave', 'warn'),
  opt('inactive', 'Inactive', 'neutral'),
  opt('terminated', 'Terminated', 'bad'),
  opt('resigned', 'Resigned', 'neutral'),
];

/** How someone is employed (the employee record's `employment_type`). */
export const EMPLOYMENT_TYPE = [
  opt('full_time', 'Full time', 'neutral'),
  opt('part_time', 'Part time', 'neutral'),
  opt('contract', 'Contract', 'neutral'),
  opt('intern', 'Intern', 'neutral'),
];

export const PAYSLIP_STATUS = [
  opt('draft', 'Draft', 'neutral'),
  opt('finalized', 'Approved', 'accent'),
  opt('paid', 'Paid', 'good'),
  opt('cancelled', 'Cancelled', 'bad'),
];

export const LOAN_STATUS = [
  opt('requested', 'Asked for', 'warn'),
  opt('approved', 'Ready to pay out', 'accent'),
  opt('active', 'Being repaid', 'accent'),
  opt('settled', 'Repaid', 'good'),
  opt('written_off', 'Written off', 'neutral'),
  opt('rejected', 'Turned down', 'bad'),
  opt('cancelled', 'Cancelled', 'neutral'),
];

/** The same, as the employee reads it. */
export const MY_LOAN_STATUS = [
  opt('requested', 'Waiting for an answer', 'warn'),
  opt('approved', 'Approved, not paid yet', 'accent'),
  opt('active', 'Being repaid', 'accent'),
  opt('settled', 'Repaid', 'good'),
  opt('written_off', 'Nothing more to repay', 'neutral'),
  opt('rejected', 'Turned down', 'bad'),
  opt('cancelled', 'Cancelled', 'neutral'),
];

export const REVIEW_STATUS = [
  opt('draft', 'Draft', 'neutral'),
  opt('submitted', 'Submitted', 'warn'),
  opt('approved', 'Approved', 'good'),
  opt('acknowledged', 'Acknowledged', 'good'),
];

export const GOAL_STATUS = [
  opt('draft', 'Draft', 'neutral'),
  opt('active', 'Active', 'accent'),
  opt('completed', 'Completed', 'good'),
  opt('cancelled', 'Cancelled', 'bad'),
];

export const ENROLLMENT_STATUS = [
  opt('assigned', 'Assigned', 'neutral'),
  opt('in_progress', 'In progress', 'accent'),
  opt('completed', 'Completed', 'good'),
  opt('cancelled', 'Cancelled', 'bad'),
];

export const BENEFIT_STATUS = [
  opt('active', 'Active', 'good'),
  opt('terminated', 'Ended', 'neutral'),
];

/** The option for `value`, or a neutral one named after it. */
export function optionOf(options: readonly ErpFieldOption[], value: unknown): ErpFieldOption {
  const key = typeof value === 'string' ? value.toLowerCase() : '';
  return options.find((o) => o.value === key) ?? opt(key, key ? humanize(key) : '—', 'neutral');
}
