import type { ErpFieldOption } from '@erp/kit/entity';

export const RETURN_REASON_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Wrong item sent', label: 'Wrong item sent' },
  { value: 'Wrong size or color', label: 'Wrong size or color' },
  { value: 'Arrived damaged', label: 'Arrived damaged' },
  { value: 'Does not work', label: 'Does not work' },
  { value: 'Missing parts', label: 'Missing parts' },
  { value: 'Not as described', label: 'Not as described' },
  { value: 'Arrived too late', label: 'Arrived too late' },
  { value: 'Ordered by mistake', label: 'Ordered by mistake' },
  { value: 'Changed their mind', label: 'Changed their mind' },
];
