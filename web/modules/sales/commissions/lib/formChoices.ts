import type { ErpFieldOption } from '@erp/kit/entity';

export const COMMISSION_REASON_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Paid too much on an earlier run', label: 'Paid too much on an earlier run' },
  { value: 'Paid too little on an earlier run', label: 'Paid too little on an earlier run' },
  { value: 'The customer returned the goods', label: 'The customer returned the goods' },
  { value: 'Sale rung up under another person', label: 'Sale rung up under another person' },
  { value: 'Sale shared between two people', label: 'Sale shared between two people' },
  { value: 'Bonus for reaching the target', label: 'Bonus for reaching the target' },
];
