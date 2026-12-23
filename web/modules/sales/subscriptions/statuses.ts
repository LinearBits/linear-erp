import type { ErpFieldOption } from '@erp/kit/entity';

/** A subscription starts pending; the lifecycle functions and the renewal job reach the rest. */
export const SUBSCRIPTION_STATUSES: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'active', label: 'Active', tone: 'good', selectable: false },
  { value: 'paused', label: 'Paused', tone: 'neutral', selectable: false },
  { value: 'overdue', label: 'Overdue', tone: 'bad', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];

export const BILLING_CYCLES: readonly ErpFieldOption[] = [
  { value: 'monthly', label: 'Monthly' },
  { value: 'quarterly', label: 'Quarterly' },
  { value: 'annually', label: 'Annually' },
];

export const EMAIL_INVOICES: readonly ErpFieldOption[] = [
  { value: 'company', label: 'As the company’s finance settings say' },
  { value: 'yes', label: 'Yes' },
  { value: 'no', label: 'No' },
];
