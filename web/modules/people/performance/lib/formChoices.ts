import type { ErpFieldOption } from '@erp/kit/entity';

export const GOAL_METRIC_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Sales this month', label: 'Sales this month' },
  { value: 'Sales this quarter', label: 'Sales this quarter' },
  { value: 'New customers', label: 'New customers' },
  { value: 'Average rating', label: 'Average rating' },
  { value: 'Hours to first reply', label: 'Hours to first reply' },
  { value: 'Orders on time (%)', label: 'Orders on time (%)' },
  { value: 'Items that match (%)', label: 'Items that match (%)' },
  { value: 'Tasks finished on time (%)', label: 'Tasks finished on time (%)' },
  { value: 'Value written off each month', label: 'Value written off each month' },
];
