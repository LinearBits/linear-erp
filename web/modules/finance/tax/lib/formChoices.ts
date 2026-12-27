import type { ErpFieldOption } from '@erp/kit/entity';

export const TAX_CATEGORY_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'standard', label: 'Standard' },
  { value: 'reduced', label: 'Reduced' },
  { value: 'zero', label: 'Zero' },
  { value: 'exempt', label: 'Exempt' },
  { value: 'food', label: 'Food' },
  { value: 'medicine', label: 'Medicine' },
  { value: 'books', label: 'Books' },
];
