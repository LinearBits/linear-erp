import type { ErpFieldOption } from '@erp/kit/entity';

export const LEAD_TIME_OPTIONS: readonly ErpFieldOption[] = [
  { value: '1', label: '1 day' },
  { value: '2', label: '2 days' },
  { value: '3', label: '3 days' },
  { value: '7', label: '1 week' },
  { value: '14', label: '2 weeks' },
  { value: '30', label: '1 month' },
  { value: '60', label: '2 months' },
  { value: '90', label: '3 months' },
];

export const MIN_AGE_OPTIONS: readonly ErpFieldOption[] = [
  { value: '16', label: '16' },
  { value: '18', label: '18' },
  { value: '21', label: '21' },
];

export const PACK_SIZE_OPTIONS: readonly ErpFieldOption[] = [
  { value: '1', label: '1' },
  { value: '2', label: '2' },
  { value: '4', label: '4' },
  { value: '6', label: '6' },
  { value: '10', label: '10' },
  { value: '12', label: '12' },
  { value: '24', label: '24' },
  { value: '48', label: '48' },
  { value: '100', label: '100' },
];
