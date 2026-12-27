import type { ErpFieldOption } from '@erp/kit/entity';

export const SHIFT_ROLE_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Cashier', label: 'Cashier' },
  { value: 'Sales floor', label: 'Sales floor' },
  { value: 'Barista', label: 'Barista' },
  { value: 'Kitchen', label: 'Kitchen' },
  { value: 'Waiter', label: 'Waiter' },
  { value: 'Warehouse', label: 'Warehouse' },
  { value: 'Driver', label: 'Driver' },
  { value: 'Security', label: 'Security' },
  { value: 'Cleaning', label: 'Cleaning' },
  { value: 'Shift lead', label: 'Shift lead' },
];
