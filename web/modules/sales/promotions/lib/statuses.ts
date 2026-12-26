import type { ErpFieldOption } from '@erp/kit/entity';

/** Only `draft` is a save; the lifecycle functions reach the rest. */
export const PROMOTION_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'active', label: 'Active', tone: 'good', selectable: false },
  { value: 'paused', label: 'Paused', tone: 'warn', selectable: false },
  { value: 'expired', label: 'Expired', tone: 'neutral', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
];

export const PROMOTION_TYPES: readonly ErpFieldOption[] = [
  { value: 'percentage', label: 'Percentage off' },
  { value: 'fixed_amount', label: 'Amount off' },
  { value: 'buy_x_get_y', label: 'Buy X, get Y' },
  { value: 'tiered_discount', label: 'Tiered discount' },
];
