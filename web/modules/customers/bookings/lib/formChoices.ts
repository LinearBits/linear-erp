import type { ErpFieldOption } from '@erp/kit/entity';

export const DURATION_OPTIONS: readonly ErpFieldOption[] = [
  { value: '15', label: '15 minutes' },
  { value: '20', label: '20 minutes' },
  { value: '30', label: '30 minutes' },
  { value: '45', label: '45 minutes' },
  { value: '60', label: '1 hour' },
  { value: '90', label: '1 hour 30 minutes' },
  { value: '120', label: '2 hours' },
  { value: '180', label: '3 hours' },
  { value: '240', label: '4 hours' },
  { value: '480', label: '8 hours' },
];

export const SERVICE_CATEGORY_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Consultations', label: 'Consultations' },
  { value: 'Sessions', label: 'Sessions' },
  { value: 'Classes', label: 'Classes' },
  { value: 'Hair and beauty', label: 'Hair and beauty' },
  { value: 'Health', label: 'Health' },
  { value: 'Lessons and fitness', label: 'Lessons and fitness' },
  { value: 'Repairs', label: 'Repairs' },
  { value: 'Home services', label: 'Home services' },
  { value: 'Visits', label: 'Visits' },
];
