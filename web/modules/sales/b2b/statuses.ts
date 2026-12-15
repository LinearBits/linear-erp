import type { ErpFieldOption } from '@erp/kit/entity';

/** A contract is drafted by a save; activate and terminate reach the rest. */
export const CONTRACT_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'active', label: 'Active', tone: 'good', selectable: false },
  { value: 'terminated', label: 'Terminated', tone: 'bad', selectable: false },
];
