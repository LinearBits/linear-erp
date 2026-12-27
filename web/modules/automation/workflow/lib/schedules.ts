import { countOf, formatList } from '@erp/kit/format';
import { CRON_PRESETS, CUSTOM_CRON_EVENT } from './stepKinds';
import type { WorkflowNodeData } from './types';

/** A schedule people can choose without writing cron: a cron expression as an hour, a day, a week or a month. */
export type Schedule =
  | { readonly every: 'hour'; readonly minute: number }
  | { readonly every: 'day'; readonly time: string }
  /** `days` as cron counts them: 0 is Sunday. */
  | { readonly every: 'week'; readonly days: readonly number[]; readonly time: string }
  | { readonly every: 'month'; readonly day: number; readonly time: string }
  | { readonly every: 'custom'; readonly cron: string };

export const WEEKDAYS = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
] as const;

export const MORNING = '08:00';

const two = (value: number): string => String(value).padStart(2, '0');

function whole(text: string, min: number, max: number): number | null {
  if (!/^\d{1,2}$/.test(text)) return null;
  const value = Number(text);
  return value >= min && value <= max ? value : null;
}

/** "1-5" and "1,3" as days of the week; null for anything else. */
function weekdays(text: string): number[] | null {
  const days = new Set<number>();
  for (const part of text.split(',')) {
    const [from = '', to = from, ...rest] = part.split('-');
    const first = whole(from, 0, 7);
    const last = whole(to, 0, 7);
    if (first === null || last === null || first > last || rest.length > 0) return null;
    for (let day = first; day <= last; day += 1) days.add(day % 7);
  }
  return [...days].sort((a, b) => a - b);
}

export function readSchedule({ event, cron }: Pick<WorkflowNodeData, 'event' | 'cron'>): Schedule {
  const expression = (event === CUSTOM_CRON_EVENT ? cron : CRON_PRESETS[event ?? ''])?.trim() ?? '';
  const custom: Schedule = { every: 'custom', cron: expression };
  const [minutes = '', hours = '', day = '', month = '', weekday = '', ...rest] =
    expression.split(/\s+/);
  const minute = whole(minutes, 0, 59);
  if (minute === null || month !== '*' || rest.length > 0) return custom;
  if (hours === '*' && day === '*' && weekday === '*') return { every: 'hour', minute };
  const hour = whole(hours, 0, 23);
  if (hour === null) return custom;
  const time = `${two(hour)}:${two(minute)}`;
  if (day === '*' && weekday === '*') return { every: 'day', time };
  if (day === '*') {
    const days = weekdays(weekday);
    return days ? { every: 'week', days, time } : custom;
  }
  const date = whole(day, 1, 31);
  return date !== null && weekday === '*' ? { every: 'month', day: date, time } : custom;
}

export function cronOf(schedule: Schedule): string {
  if (schedule.every === 'custom') return schedule.cron;
  if (schedule.every === 'hour') return `${schedule.minute} * * * *`;
  const [hour = 0, minute = 0] = (schedule.time || '00:00').split(':').map(Number);
  const at = `${minute} ${hour}`;
  switch (schedule.every) {
    case 'day':
      return `${at} * * *`;
    case 'week':
      return `${at} * * ${schedule.days.join(',')}`;
    case 'month':
      return `${at} ${schedule.day} * *`;
  }
}

/** The start settings a schedule is stored as. */
export function writeSchedule(schedule: Schedule): Pick<WorkflowNodeData, 'event' | 'cron'> {
  const cron = cronOf(schedule);
  const preset = Object.keys(CRON_PRESETS).find((event) => CRON_PRESETS[event] === cron);
  return preset ? { event: preset, cron: undefined } : { event: CUSTOM_CRON_EVENT, cron };
}

const isWorkWeek = (days: readonly number[]) => days.join() === '1,2,3,4,5';

/** "Every Monday and Thursday at 08:00". */
export function scheduleWords(schedule: Schedule): string {
  switch (schedule.every) {
    case 'hour':
      return schedule.minute === 0
        ? 'Every hour'
        : `Every hour, ${countOf(schedule.minute, 'minute')} past the hour`;
    case 'day':
      return `Every day at ${schedule.time}`;
    case 'week':
      return isWorkWeek(schedule.days)
        ? `Monday to Friday at ${schedule.time}`
        : `Every ${formatList(schedule.days.map((day) => WEEKDAYS[day] ?? ''))} at ${schedule.time}`;
    case 'month':
      return `On day ${schedule.day} of every month at ${schedule.time}`;
    case 'custom':
      return schedule.cron ? `On the schedule ${schedule.cron}` : 'Set when it runs';
  }
}

/** Every time zone the browser knows, the ones of a region together. */
export function timeZones(): readonly { readonly zone: string; readonly region: string }[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] };
  return (intl.supportedValuesOf?.('timeZone') ?? []).map((zone) => ({
    zone,
    region: zone.includes('/') ? zone.slice(0, zone.indexOf('/')) : 'Other',
  }));
}
