import type { ErpFieldOption } from '@erp/kit/entity';

export const DECIMAL_OPTIONS: readonly ErpFieldOption[] = [
  { value: '0', label: '0, as in 1200' },
  { value: '2', label: '2, as in 1200.50' },
  { value: '3', label: '3, as in 1200.500' },
];
