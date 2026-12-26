import type { ErpFieldOption } from '@erp/kit/entity';

export const DEPRECIATION_METHODS: readonly ErpFieldOption[] = [
  { value: 'straight_line', label: 'Straight line' },
  { value: 'declining_balance', label: 'Declining balance' },
];
