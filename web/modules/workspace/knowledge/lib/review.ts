import type { ErpFieldOption } from '@erp/kit/entity';

/** Where an article stands in review (`approval_status`), worded the same on every screen. */
export const REVIEW_STATES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'pending_review', label: 'Waiting for review', tone: 'accent' },
  { value: 'changes_requested', label: 'Changes requested', tone: 'warn' },
  { value: 'approved', label: 'Approved', tone: 'good' },
  { value: 'rejected', label: 'Rejected', tone: 'bad' },
];

/** The review state for a stored value; an unknown value reads as itself, null when empty. */
export function reviewState(value: string): ErpFieldOption | null {
  if (!value) return null;
  return REVIEW_STATES.find((s) => s.value === value) ?? { value, label: value.replace(/_/g, ' ') };
}
