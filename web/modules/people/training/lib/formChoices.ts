import type { ErpFieldOption } from '@erp/kit/entity';

export const RENEWAL_MONTHS_OPTIONS: readonly ErpFieldOption[] = [
  { value: '6', label: '6 months' },
  { value: '12', label: '1 year' },
  { value: '24', label: '2 years' },
  { value: '36', label: '3 years' },
  { value: '60', label: '5 years' },
];
