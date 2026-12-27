import type { ErpFormPreset } from '@erp/kit/entity';

export const SHIFT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'early',
    label: 'Early, 06:00 to 14:00',
    category: 'Eight hours',
    description: 'Tomorrow.',
    values: { shift_start: '@tomorrowT06:00', shift_end: '@tomorrowT14:00' },
  },
  {
    id: 'day',
    label: 'Day, 09:00 to 17:00',
    category: 'Eight hours',
    description: 'Tomorrow.',
    values: { shift_start: '@tomorrowT09:00', shift_end: '@tomorrowT17:00' },
  },
  {
    id: 'late',
    label: 'Late, 14:00 to 22:00',
    category: 'Eight hours',
    description: 'Tomorrow.',
    values: { shift_start: '@tomorrowT14:00', shift_end: '@tomorrowT22:00' },
  },
  {
    id: 'night',
    label: 'Night, 22:00 to 06:00',
    category: 'Eight hours',
    description: 'Tomorrow, ending the next morning.',
    values: { shift_start: '@tomorrowT22:00', shift_end: '@today+2dT06:00' },
  },
  {
    id: 'opening',
    label: 'Opening, 07:00 to 12:00',
    category: 'Short',
    description: 'Tomorrow. Unlock, set up and open the tills.',
    values: {
      shift_start: '@tomorrowT07:00',
      shift_end: '@tomorrowT12:00',
      description: 'Unlock, lights and alarm.\nSet up the counter.\nCount and open the tills.',
    },
  },
  {
    id: 'lunch-rush',
    label: 'Lunch help, 11:00 to 15:00',
    category: 'Short',
    description: 'Tomorrow.',
    values: { shift_start: '@tomorrowT11:00', shift_end: '@tomorrowT15:00' },
  },
  {
    id: 'closing',
    label: 'Closing, 17:00 to 23:00',
    category: 'Short',
    description: 'Tomorrow. Clean, count and lock up.',
    values: {
      shift_start: '@tomorrowT17:00',
      shift_end: '@tomorrowT23:00',
      description:
        'Count and close the tills.\nClean the counter and take out the trash.\nAlarm and lock.',
    },
  },
  {
    id: 'saturday',
    label: 'Saturday, 10:00 to 18:00',
    category: 'Weekend',
    description: 'The next Saturday.',
    values: { shift_start: '@next:saturdayT10:00', shift_end: '@next:saturdayT18:00' },
  },
  {
    id: 'sunday',
    label: 'Sunday, 12:00 to 18:00',
    category: 'Weekend',
    description: 'The next Sunday.',
    values: { shift_start: '@next:sundayT12:00', shift_end: '@next:sundayT18:00' },
  },
];

export const SCHEDULE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'this-week',
    label: 'This week',
    category: 'Weekly',
    description: 'All seven days.',
    values: { name: 'Week of {{@weekStart}}', start_date: '@weekStart', end_date: '@weekEnd' },
  },
  {
    id: 'next-week',
    label: 'Next week',
    category: 'Weekly',
    description: 'Publish it a few days before.',
    values: {
      name: 'Week of {{@weekStart+1w}}',
      start_date: '@weekStart+1w',
      end_date: '@weekEnd+1w',
    },
  },
  {
    id: 'two-weeks',
    label: 'The next two weeks',
    category: 'Weekly',
    description: 'Gives people time to swap.',
    values: {
      name: 'Two weeks from {{@weekStart+1w}}',
      start_date: '@weekStart+1w',
      end_date: '@weekEnd+2w',
    },
  },
  {
    id: 'next-month',
    label: 'Next month',
    category: 'Monthly',
    description: 'The first to the last day.',
    values: { name: '{{@month+1m}}', start_date: '@monthStart+1m', end_date: '@monthEnd+1m' },
  },
  {
    id: 'holiday-season',
    label: 'Holiday season',
    category: 'Monthly',
    description: 'All of December, with longer hours.',
    values: {
      name: 'Holiday season {{@year}}',
      start_date: '{{@year}}-12-01',
      end_date: '@yearEnd',
      description: 'Longer opening hours. No leave without asking first.',
    },
  },
];
