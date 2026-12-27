import { describe, expect, it } from 'vitest';
import { readSchedule, scheduleWords, writeSchedule, type Schedule } from './schedules';
import { CRON_PRESETS, CUSTOM_CRON_EVENT } from './stepKinds';

const cron = (text: string) => readSchedule({ event: CUSTOM_CRON_EVENT, cron: text });

describe('schedules', () => {
  it('reads the cron people write most as a choice, and leaves the rest as text', () => {
    expect(cron('15 * * * *')).toEqual({ every: 'hour', minute: 15 });
    expect(cron('30 8 * * *')).toEqual({ every: 'day', time: '08:30' });
    expect(cron('0 17 * * 1-5')).toEqual({ every: 'week', days: [1, 2, 3, 4, 5], time: '17:00' });
    expect(cron('0 9 * * 7,3')).toEqual({ every: 'week', days: [0, 3], time: '09:00' });
    expect(cron('0 6 28 * *')).toEqual({ every: 'month', day: 28, time: '06:00' });
    for (const text of ['*/5 * * * *', '0 8 1 1 *', '0 8 1 * 1', '0 8 * * MON', '0 8 32 * *', ''])
      expect(cron(text)).toEqual({ every: 'custom', cron: text });
    for (const days of ['5-1', '1-3-5', 'x-5', '1-x', '1-8', '1,'])
      expect(cron(`0 8 * * ${days}`), days).toEqual({ every: 'custom', cron: `0 8 * * ${days}` });
  });

  it('stores every choice as the cron it was read from', () => {
    const choices: Schedule[] = [
      { every: 'hour', minute: 5 },
      { every: 'day', time: '08:30' },
      { every: 'week', days: [1, 4], time: '07:05' },
      { every: 'month', day: 1, time: '23:59' },
    ];
    for (const schedule of choices) expect(readSchedule(writeSchedule(schedule))).toEqual(schedule);
    expect(writeSchedule({ every: 'week', days: [1, 4], time: '07:05' })).toEqual({
      event: CUSTOM_CRON_EVENT,
      cron: '5 7 * * 1,4',
    });
  });

  it('keeps the schedules that have a name of their own', () => {
    for (const event of Object.keys(CRON_PRESETS))
      expect(writeSchedule(readSchedule({ event }))).toEqual({ event, cron: undefined });
  });

  it('says when it runs, and what is missing', () => {
    expect(scheduleWords(cron('0 * * * *'))).toBe('Every hour');
    expect(scheduleWords(cron('15 * * * *'))).toBe('Every hour, 15 minutes past the hour');
    expect(scheduleWords(cron('1 * * * *'))).toBe('Every hour, 1 minute past the hour');
    expect(scheduleWords(cron('0 17 * * 1-5'))).toBe('Monday to Friday at 17:00');
    expect(scheduleWords(cron('0 8 * * 1,4'))).toBe('Every Monday and Thursday at 08:00');
    expect(scheduleWords(cron('0 0 1 * *'))).toBe('On day 1 of every month at 00:00');
    expect(scheduleWords(cron('*/5 * * * *'))).toBe('On the schedule */5 * * * *');
    expect(scheduleWords(cron(''))).toBe('Set when it runs');
  });
});
