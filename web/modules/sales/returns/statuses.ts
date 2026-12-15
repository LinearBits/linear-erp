import type { ErpFieldOption } from '@erp/kit/entity';

/** An item's own status, set on its form. */
export const RMA_ITEM_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'submitted', label: 'Submitted', tone: 'accent' },
  { value: 'approved', label: 'Approved', tone: 'good' },
  { value: 'rejected', label: 'Rejected', tone: 'bad' },
];

/** A request is drafted by a save; submit, approve, and reject reach the rest. */
export const RMA_REQUEST_STATUSES: readonly ErpFieldOption[] = RMA_ITEM_STATUSES.map((option) =>
  option.value === 'draft' ? option : { ...option, selectable: false },
);

export const RMA_PRIORITIES: readonly ErpFieldOption[] = [
  { value: 'low', label: 'Low', tone: 'neutral' },
  { value: 'normal', label: 'Normal', tone: 'neutral' },
  { value: 'high', label: 'High', tone: 'warn' },
  { value: 'urgent', label: 'Urgent', tone: 'bad' },
];
