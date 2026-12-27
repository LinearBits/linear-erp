import type { ErpFieldOption } from '@erp/kit/entity';

export const SEASON_LENGTH_OPTIONS: readonly ErpFieldOption[] = [
  { value: '4', label: '4, a year of quarters' },
  { value: '12', label: '12, a year of months' },
  { value: '52', label: '52, a year of weeks' },
];

export const COVERAGE_OPTIONS: readonly ErpFieldOption[] = [
  { value: '50', label: '50%, a narrow range' },
  { value: '80', label: '80%, the usual choice' },
  { value: '90', label: '90%' },
  { value: '95', label: '95%, a wide range' },
];
