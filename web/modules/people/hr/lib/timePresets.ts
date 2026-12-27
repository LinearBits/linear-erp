import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const TIME_LOG_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'full-day',
    label: 'Full day, 8 hours',
    category: 'Today',
    description: 'Pick the task they worked on.',
    values: { log_date: '@today', hours: 8 },
  },
  {
    id: 'half-day',
    label: 'Half a day, 4 hours',
    category: 'Today',
    description: 'Pick the task they worked on.',
    values: { log_date: '@today', hours: 4 },
  },
  {
    id: 'meeting',
    label: 'Meeting, 1 hour',
    category: 'Today',
    description: 'Time spent on planning or a call.',
    values: { log_date: '@today', hours: 1, description: 'Meeting' },
  },
  {
    id: 'yesterday',
    label: 'Yesterday, 8 hours',
    category: 'Earlier',
    description: 'For a day someone forgot to fill in.',
    values: { log_date: '@today-1d', hours: 8, description: 'Added a day later' },
  },
];

export const ATTENDANCE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'day-shift',
    label: 'Present, 09:00 to 17:00',
    category: 'Today',
    description: 'A normal day at work.',
    values: {
      work_date: '@today',
      status: 'present',
      clock_in: '@todayT09:00',
      clock_out: '@todayT17:00',
    },
  },
  {
    id: 'morning-half',
    label: 'Half day, morning',
    category: 'Today',
    description: 'Left at 13:00.',
    values: {
      work_date: '@today',
      status: 'half_day',
      clock_in: '@todayT09:00',
      clock_out: '@todayT13:00',
    },
  },
  {
    id: 'absent',
    label: 'Absent',
    category: 'Today',
    description: 'Write down if they called.',
    values: { work_date: '@today', status: 'absent', notes: 'Called in:\nReason given:' },
  },
  {
    id: 'forgot-yesterday',
    label: 'Forgot to clock in yesterday',
    category: 'Earlier',
    description: 'Fix the times with the person.',
    values: {
      work_date: '@today-1d',
      status: 'present',
      clock_in: '@today-1dT09:00',
      clock_out: '@today-1dT17:00',
      notes: 'Forgot to clock in. Times confirmed by:',
    },
  },
];

export const HOLIDAY_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'new-year',
    label: 'New Year’s Day',
    category: 'Many countries',
    description: 'The same date every year.',
    values: { name: 'New Year’s Day', holiday_date: '{{@year}}-01-01', repeats_yearly: true },
  },
  {
    id: 'labor-day-may',
    label: 'Labor Day, May 1',
    category: 'Many countries',
    description: 'The same date every year.',
    values: { name: 'Labor Day', holiday_date: '{{@year}}-05-01', repeats_yearly: true },
  },
  {
    id: 'christmas',
    label: 'Christmas Day',
    category: 'Many countries',
    description: 'The same date every year.',
    values: { name: 'Christmas Day', holiday_date: '{{@year}}-12-25', repeats_yearly: true },
  },
  {
    id: 'eg-christmas',
    label: 'Coptic Christmas',
    category: 'Egypt',
    description: 'The same date every year.',
    values: { name: 'Coptic Christmas', holiday_date: '{{@year}}-01-07', repeats_yearly: true },
  },
  {
    id: 'eg-jan25',
    label: 'January 25 Revolution Day',
    category: 'Egypt',
    description: 'The same date every year.',
    values: {
      name: 'January 25 Revolution Day',
      holiday_date: '{{@year}}-01-25',
      repeats_yearly: true,
    },
  },
  {
    id: 'eg-sinai',
    label: 'Sinai Liberation Day',
    category: 'Egypt',
    description: 'The same date every year.',
    values: { name: 'Sinai Liberation Day', holiday_date: '{{@year}}-04-25', repeats_yearly: true },
  },
  {
    id: 'eg-june30',
    label: 'June 30 Revolution Day',
    category: 'Egypt',
    description: 'The same date every year.',
    values: {
      name: 'June 30 Revolution Day',
      holiday_date: '{{@year}}-06-30',
      repeats_yearly: true,
    },
  },
  {
    id: 'eg-july23',
    label: 'July 23 Revolution Day',
    category: 'Egypt',
    description: 'The same date every year.',
    values: {
      name: 'July 23 Revolution Day',
      holiday_date: '{{@year}}-07-23',
      repeats_yearly: true,
    },
  },
  {
    id: 'eg-oct6',
    label: 'Armed Forces Day',
    category: 'Egypt',
    description: 'The same date every year.',
    values: { name: 'Armed Forces Day', holiday_date: '{{@year}}-10-06', repeats_yearly: true },
  },
  {
    id: 'sa-founding',
    label: 'Founding Day',
    category: 'Gulf',
    description: 'The same date every year.',
    values: { name: 'Founding Day', holiday_date: '{{@year}}-02-22', repeats_yearly: true },
  },
  {
    id: 'sa-national',
    label: 'Saudi National Day',
    category: 'Gulf',
    description: 'The same date every year.',
    values: { name: 'Saudi National Day', holiday_date: '{{@year}}-09-23', repeats_yearly: true },
  },
  {
    id: 'ae-national',
    label: 'UAE National Day',
    category: 'Gulf',
    description: 'The same date every year.',
    values: { name: 'UAE National Day', holiday_date: '{{@year}}-12-02', repeats_yearly: true },
  },
  {
    id: 'us-juneteenth',
    label: 'Juneteenth',
    category: 'United States',
    description: 'The same date every year.',
    values: { name: 'Juneteenth', holiday_date: '{{@year}}-06-19', repeats_yearly: true },
  },
  {
    id: 'us-independence',
    label: 'Independence Day',
    category: 'United States',
    description: 'The same date every year.',
    values: { name: 'Independence Day', holiday_date: '{{@year}}-07-04', repeats_yearly: true },
  },
  {
    id: 'us-veterans',
    label: 'Veterans Day',
    category: 'United States',
    description: 'The same date every year.',
    values: { name: 'Veterans Day', holiday_date: '{{@year}}-11-11', repeats_yearly: true },
  },
  {
    id: 'uk-boxing',
    label: 'Boxing Day',
    category: 'Europe',
    description: 'The same date every year.',
    values: { name: 'Boxing Day', holiday_date: '{{@year}}-12-26', repeats_yearly: true },
  },
  {
    id: 'de-unity',
    label: 'German Unity Day',
    category: 'Europe',
    description: 'The same date every year.',
    values: { name: 'German Unity Day', holiday_date: '{{@year}}-10-03', repeats_yearly: true },
  },
  {
    id: 'fr-bastille',
    label: 'Bastille Day',
    category: 'Europe',
    description: 'The same date every year.',
    values: { name: 'Bastille Day', holiday_date: '{{@year}}-07-14', repeats_yearly: true },
  },
  {
    id: 'eid-al-fitr',
    label: 'Eid al-Fitr',
    category: 'Moves each year',
    description:
      'The date moves each year. Enter the day announced, and add one entry for each day off.',
    values: { name: 'Eid al-Fitr', repeats_yearly: false },
  },
  {
    id: 'eid-al-adha',
    label: 'Eid al-Adha',
    category: 'Moves each year',
    description:
      'The date moves each year. Enter the day announced, and add one entry for each day off.',
    values: { name: 'Eid al-Adha', repeats_yearly: false },
  },
  {
    id: 'easter-monday',
    label: 'Easter Monday',
    category: 'Moves each year',
    description: 'The date moves each year. Enter it for this year.',
    values: { name: 'Easter Monday', repeats_yearly: false },
  },
  {
    id: 'stocktake',
    label: 'Closed for stocktaking',
    category: 'Moves each year',
    description: 'A company day off you choose.',
    values: {
      name: 'Closed for stocktaking',
      repeats_yearly: false,
      notes: 'Who still works that day:',
    },
  },
];

export const HOLIDAY_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'new-year',
    label: 'New Year’s Day',
    description: 'January 1, every year.',
    payload: { name: 'New Year’s Day', holiday_date: '{{@year}}-01-01', repeats_yearly: true },
  },
  {
    id: 'labor-day',
    label: 'Labor Day, May 1',
    description: 'May 1, every year. Leave it out where the date is different.',
    payload: { name: 'Labor Day', holiday_date: '{{@year}}-05-01', repeats_yearly: true },
  },
];
