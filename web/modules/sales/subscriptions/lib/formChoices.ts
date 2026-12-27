import type { ErpFieldOption } from '@erp/kit/entity';

export const TRIAL_DAYS_OPTIONS: readonly ErpFieldOption[] = [
  { value: '0', label: 'No trial' },
  { value: '7', label: '7 days' },
  { value: '14', label: '14 days' },
  { value: '30', label: '30 days' },
  { value: '60', label: '60 days' },
];
