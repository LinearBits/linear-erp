import type { ErpFormPreset } from '@erp/kit/entity';

export const TIMESHEET_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'this-week',
    label: 'This week',
    category: 'Weekly',
    description: 'All seven days.',
    values: { name: 'Week of {{@weekStart}}', period_start: '@weekStart', period_end: '@weekEnd' },
  },
  {
    id: 'last-week',
    label: 'Last week',
    category: 'Weekly',
    description: 'For hours that came in late.',
    values: {
      name: 'Week of {{@weekStart-1w}}',
      period_start: '@weekStart-1w',
      period_end: '@weekEnd-1w',
    },
  },
  {
    id: 'two-weeks',
    label: 'Two weeks',
    category: 'Longer',
    description: 'This week and the next.',
    values: {
      name: 'Two weeks from {{@weekStart}}',
      period_start: '@weekStart',
      period_end: '@weekEnd+1w',
    },
  },
  {
    id: 'this-month',
    label: 'This month',
    category: 'Longer',
    description: 'The first to the last day.',
    values: { name: '{{@month}}', period_start: '@monthStart', period_end: '@monthEnd' },
  },
  {
    id: 'last-month',
    label: 'Last month',
    category: 'Longer',
    description: 'For a month you are closing.',
    values: { name: '{{@month-1m}}', period_start: '@monthStart-1m', period_end: '@monthEnd-1m' },
  },
];

export const TIMESHEET_ENTRY_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'day-9-5',
    label: 'Day, 09:00 to 17:00',
    category: 'Today',
    description: 'Change the times if the day was different.',
    values: { work_date: '@today', clock_in: '@todayT09:00', clock_out: '@todayT17:00' },
  },
  {
    id: 'morning',
    label: 'Morning, 08:00 to 12:00',
    category: 'Today',
    description: 'Change the times if the day was different.',
    values: { work_date: '@today', clock_in: '@todayT08:00', clock_out: '@todayT12:00' },
  },
  {
    id: 'evening',
    label: 'Evening, 16:00 to 23:00',
    category: 'Today',
    description: 'Change the times if the day was different.',
    values: { work_date: '@today', clock_in: '@todayT16:00', clock_out: '@todayT23:00' },
  },
  {
    id: 'night',
    label: 'Last night, 22:00 to 06:00',
    category: 'Earlier',
    description: 'Counted on the day it started.',
    values: { work_date: '@today-1d', clock_in: '@today-1dT22:00', clock_out: '@todayT06:00' },
  },
  {
    id: 'hours-only',
    label: 'Hours without clock times',
    category: 'Earlier',
    description: 'For work agreed by the day.',
    values: { work_date: '@today', hours: 8 },
  },
];
