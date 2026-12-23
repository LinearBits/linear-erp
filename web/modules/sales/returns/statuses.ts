import type { ErpFieldOption } from '@erp/kit/entity';

/** An item's own status, set on its form. */
export const RMA_ITEM_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'submitted', label: 'Submitted', tone: 'accent' },
  { value: 'approved', label: 'Approved', tone: 'good' },
  { value: 'rejected', label: 'Rejected', tone: 'bad' },
];

/** A request is drafted by a save; its own steps reach the rest. */
export const RMA_REQUEST_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'submitted', label: 'Submitted', tone: 'accent', selectable: false },
  { value: 'approved', label: 'Approved', tone: 'good', selectable: false },
  { value: 'received', label: 'Goods arrived', tone: 'warn', selectable: false },
  { value: 'closed', label: 'Closed', tone: 'neutral', selectable: false },
  { value: 'rejected', label: 'Rejected', tone: 'bad', selectable: false },
];

export const RMA_CONDITIONS: readonly ErpFieldOption[] = [
  { value: 'new', label: 'New', tone: 'good' },
  { value: 'opened', label: 'Opened', tone: 'neutral' },
  { value: 'damaged', label: 'Damaged', tone: 'warn' },
  { value: 'defective', label: 'Defective', tone: 'bad' },
];

/** Where goods that came back go. */
export const RMA_DISPOSITIONS: readonly ErpFieldOption[] = [
  { value: 'restock', label: 'Back in stock' },
  { value: 'refurbish', label: 'Refurbish, then sell' },
  { value: 'scrap', label: 'Scrap' },
  { value: 'return_to_vendor', label: 'Back to the supplier' },
];

/** How a request ended. */
export const RMA_OUTCOMES: readonly ErpFieldOption[] = [
  { value: 'refund', label: 'Refund' },
  { value: 'store_credit', label: 'Store credit' },
  { value: 'credit_note', label: 'Credit note' },
  { value: 'replacement', label: 'Replacement' },
  { value: 'none', label: 'Nothing given back' },
];

export const RMA_PRIORITIES: readonly ErpFieldOption[] = [
  { value: 'low', label: 'Low', tone: 'neutral' },
  { value: 'normal', label: 'Normal', tone: 'neutral' },
  { value: 'high', label: 'High', tone: 'warn' },
  { value: 'urgent', label: 'Urgent', tone: 'bad' },
];
